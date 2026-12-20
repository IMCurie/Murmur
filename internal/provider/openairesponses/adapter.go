package openairesponses

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider/core"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

const providerMetaKey = "openai"

type Adapter struct {
	cfg    domain.ProviderConfig
	client sdk.Client
}

func New(cfg domain.ProviderConfig, apiKey string) (core.Adapter, error) {
	baseURL := core.ResolveBaseURL(cfg)
	if err := core.ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}
	opts := []option.RequestOption{
		option.WithAPIKey(apiKey),
		option.WithMaxRetries(0),
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	} else {
		opts = append(opts, option.WithEnvironmentProduction())
	}
	for k, v := range cfg.Headers {
		opts = append(opts, option.WithHeader(k, v))
	}
	return &Adapter{
		cfg:    cfg,
		client: sdk.NewClient(opts...),
	}, nil
}

func (a *Adapter) Validate(ctx context.Context) error {
	_, err := a.client.Models.List(ctx)
	if err != nil {
		return fmt.Errorf("openai validate: %w", err)
	}
	return nil
}

func (a *Adapter) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	page, err := a.client.Models.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("openai list models: %w", err)
	}
	var out []domain.ModelInfo
	for page != nil {
		for _, m := range page.Data {
			out = append(out, domain.ModelInfo{
				Ref: domain.ModelRef{
					Provider: a.cfg.ID,
					Model:    m.ID,
				},
				DisplayName:   m.ID,
				ContextWindow: inferContextWindow(m.ID),
				Caps:          inferModelCaps(m.ID),
				Enabled:       true,
			})
		}
		page, err = page.GetNextPage()
		if err != nil {
			return nil, fmt.Errorf("openai list models page: %w", err)
		}
	}
	return out, nil
}

func inferContextWindow(modelID string) int {
	lower := strings.ToLower(modelID)
	switch {
	case strings.HasPrefix(lower, "gpt-5"), strings.HasPrefix(lower, "gpt-4.1"):
		return 1000000
	case strings.HasPrefix(lower, "o3"), strings.HasPrefix(lower, "o4"), strings.HasPrefix(lower, "o1"):
		return 200000
	default:
		return 128000
	}
}

func inferModelCaps(modelID string) domain.ModelCaps {
	lower := strings.ToLower(modelID)
	isReasoning := strings.HasPrefix(lower, "o1") ||
		strings.HasPrefix(lower, "o3") ||
		strings.HasPrefix(lower, "o4") ||
		strings.HasPrefix(lower, "gpt-5")
	return domain.ModelCaps{
		Vision:          true,
		PDF:             true,
		Reasoning:       isReasoning,
		Tools:           true,
		NativeWebSearch: true,
	}
}

type activeFuncCall struct {
	callID    string
	name      string
	argsBuf   strings.Builder
	completed bool
}

type streamState struct {
	emit             func(stream.Chunk) error
	openText         map[string]bool
	openReasoning    map[string]bool
	reasoningHasText map[string]bool
	funcCalls        map[string]*activeFuncCall
	seenSources      map[string]struct{}
	sourceSeq        int
	hasFunctionCalls bool
}

func (st *streamState) ensureTextStart(id string) error {
	if st.openText[id] {
		return nil
	}
	st.openText[id] = true
	return st.emit(stream.TextStartChunk{ID: id})
}

func (st *streamState) closeText(id string) error {
	if !st.openText[id] {
		return nil
	}
	delete(st.openText, id)
	return st.emit(stream.TextEndChunk{ID: id})
}

func (st *streamState) ensureReasoningStart(id string) error {
	if st.openReasoning[id] {
		return nil
	}
	st.openReasoning[id] = true
	return st.emit(stream.ReasoningStartChunk{ID: id})
}

func (st *streamState) closeReasoning(id string, meta domain.Metadata) error {
	if !st.openReasoning[id] {
		return nil
	}
	delete(st.openReasoning, id)
	delete(st.reasoningHasText, id)
	return st.emit(stream.ReasoningEndChunk{ID: id, ProviderMetadata: meta})
}

func (st *streamState) emitSource(urlStr, title string) error {
	if urlStr == "" {
		return nil
	}
	if _, dup := st.seenSources[urlStr]; dup {
		return nil
	}
	st.seenSources[urlStr] = struct{}{}
	st.sourceSeq++
	return st.emit(stream.SourceURLChunk{
		SourceID: fmt.Sprintf("src_%d", st.sourceSeq),
		URL:      urlStr,
		Title:    title,
	})
}

func (a *Adapter) Step(ctx context.Context, req core.StepRequest, emit func(stream.Chunk) error) (core.StepResult, error) {
	params, err := buildParams(req)
	if err != nil {
		return core.StepResult{Finish: core.FinishError}, err
	}

	s := a.client.Responses.NewStreaming(ctx, params)
	defer s.Close()

	st := &streamState{
		emit:             emit,
		openText:         make(map[string]bool),
		openReasoning:    make(map[string]bool),
		reasoningHasText: make(map[string]bool),
		funcCalls:        make(map[string]*activeFuncCall),
		seenSources:      make(map[string]struct{}),
	}

	var usage domain.Usage
	finish := core.FinishOther

	for s.Next() {
		ev := s.Current()
		switch v := ev.AsAny().(type) {
		case responses.ResponseOutputItemAddedEvent:
			if err := handleOutputItemAdded(v, st); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseReasoningSummaryTextDeltaEvent:
			id := itemOrFallback(v.ItemID, "reasoning", v.OutputIndex)
			if err := st.ensureReasoningStart(id); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}
			if v.Delta != "" {
				st.reasoningHasText[id] = true
			}
			if err := emit(stream.ReasoningDeltaChunk{ID: id, Delta: v.Delta}); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseReasoningTextDeltaEvent:
			id := itemOrFallback(v.ItemID, "reasoning", v.OutputIndex)
			if err := st.ensureReasoningStart(id); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}
			if v.Delta != "" {
				st.reasoningHasText[id] = true
			}
			if err := emit(stream.ReasoningDeltaChunk{ID: id, Delta: v.Delta}); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseTextDeltaEvent:
			id := itemOrFallback(v.ItemID, "text", v.OutputIndex)
			if err := st.ensureTextStart(id); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}
			if err := emit(stream.TextDeltaChunk{ID: id, Delta: v.Delta}); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseTextDoneEvent:
			id := itemOrFallback(v.ItemID, "text", v.OutputIndex)
			if err := st.closeText(id); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseOutputTextAnnotationAddedEvent:
			if cit, ok := v.Annotation.AsAny().(responses.ResponseOutputTextAnnotationAddedEventAnnotationURLCitation); ok {
				if err := st.emitSource(cit.URL, cit.Title); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}

		case responses.ResponseFunctionCallArgumentsDeltaEvent:
			fc, ok := st.funcCalls[v.ItemID]
			if !ok {
				continue
			}
			fc.argsBuf.WriteString(v.Delta)
			if v.Delta != "" {
				if err := emit(stream.ToolInputDeltaChunk{
					ToolCallID:     fc.callID,
					InputTextDelta: v.Delta,
				}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}

		case responses.ResponseFunctionCallArgumentsDoneEvent:
			fc, ok := st.funcCalls[v.ItemID]
			if !ok || fc.completed {
				continue
			}
			rawArgs := v.Arguments
			if strings.TrimSpace(rawArgs) == "" {
				rawArgs = fc.argsBuf.String()
			}
			if err := emitCompletedFuncCall(fc, rawArgs, emit); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseOutputItemDoneEvent:
			if err := handleOutputItemDone(v, st); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case responses.ResponseCompletedEvent:
			usage = domain.Usage{
				InputTokens:  int(v.Response.Usage.InputTokens),
				OutputTokens: int(v.Response.Usage.OutputTokens),
			}
			if st.hasFunctionCalls {
				finish = core.FinishToolCalls
			} else {
				finish = core.FinishStop
			}

		case responses.ResponseIncompleteEvent:
			usage = domain.Usage{
				InputTokens:  int(v.Response.Usage.InputTokens),
				OutputTokens: int(v.Response.Usage.OutputTokens),
			}
			switch v.Response.IncompleteDetails.Reason {
			case "max_output_tokens":
				finish = core.FinishLength
			case "content_filter":
				finish = core.FinishContentFilter
			default:
				finish = core.FinishOther
			}

		case responses.ResponseFailedEvent:
			msg := v.Response.Error.Message
			if msg == "" {
				msg = "response failed"
			}
			return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("openai responses: %s", msg)

		case responses.ResponseErrorEvent:
			msg := v.Message
			if msg == "" {
				msg = v.Code
			}
			return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("openai responses error: %s", msg)
		}
	}

	if err := s.Err(); err != nil {
		if ctx.Err() != nil {
			return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
		}
		return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("openai responses stream: %w", explain(err))
	}
	if ctx.Err() != nil {
		return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
	}

	return core.StepResult{
		Finish: finish,
		Usage:  usage,
	}, nil
}

func itemOrFallback(itemID, prefix string, outputIndex int64) string {
	if itemID != "" {
		return itemID
	}
	return fmt.Sprintf("%s_%d", prefix, outputIndex)
}

func handleOutputItemAdded(ev responses.ResponseOutputItemAddedEvent, st *streamState) error {
	switch item := ev.Item.AsAny().(type) {
	case responses.ResponseReasoningItem:
		id := itemOrFallback(item.ID, "reasoning", ev.OutputIndex)
		return st.ensureReasoningStart(id)

	case responses.ResponseFunctionToolCall:
		st.hasFunctionCalls = true
		callID := item.CallID
		if callID == "" {
			callID = item.ID
		}
		st.funcCalls[item.ID] = &activeFuncCall{
			callID: callID,
			name:   item.Name,
		}
		return st.emit(stream.ToolInputStartChunk{
			ToolCallID: callID,
			ToolName:   item.Name,
		})

	case responses.ResponseFunctionWebSearch:
		return st.emit(stream.ToolInputStartChunk{
			ToolCallID:       item.ID,
			ToolName:         "web_search",
			ProviderExecuted: true,
		})
	}
	return nil
}

func handleOutputItemDone(ev responses.ResponseOutputItemDoneEvent, st *streamState) error {
	switch item := ev.Item.AsAny().(type) {
	case responses.ResponseReasoningItem:
		id := itemOrFallback(item.ID, "reasoning", ev.OutputIndex)
		if !st.openReasoning[id] && (len(item.Summary) > 0 || item.EncryptedContent != "") {
			if err := st.ensureReasoningStart(id); err != nil {
				return err
			}
		}
		if !st.reasoningHasText[id] && len(item.Summary) > 0 {
			for _, sum := range item.Summary {
				if sum.Text != "" {
					st.reasoningHasText[id] = true
					if err := st.emit(stream.ReasoningDeltaChunk{ID: id, Delta: sum.Text}); err != nil {
						return err
					}
				}
			}
		}
		metaMap := map[string]any{}
		if item.ID != "" {
			metaMap["itemId"] = item.ID
		}
		if item.EncryptedContent != "" {
			metaMap["encryptedContent"] = item.EncryptedContent
		}
		var meta domain.Metadata
		if len(metaMap) > 0 {
			meta = domain.Metadata{providerMetaKey: metaMap}
		}
		return st.closeReasoning(id, meta)

	case responses.ResponseOutputMessage:
		id := itemOrFallback(item.ID, "text", ev.OutputIndex)
		if err := st.closeText(id); err != nil {
			return err
		}
		for _, content := range item.Content {
			if txt, ok := content.AsAny().(responses.ResponseOutputText); ok {
				for _, ann := range txt.Annotations {
					if cit, ok := ann.AsAny().(responses.ResponseOutputTextAnnotationURLCitation); ok {
						if err := st.emitSource(cit.URL, cit.Title); err != nil {
							return err
						}
					}
				}
			}
		}

	case responses.ResponseFunctionToolCall:
		st.hasFunctionCalls = true
		fc, ok := st.funcCalls[item.ID]
		if !ok {
			callID := item.CallID
			if callID == "" {
				callID = item.ID
			}
			fc = &activeFuncCall{callID: callID, name: item.Name}
			st.funcCalls[item.ID] = fc
		}
		if fc.completed {
			return nil
		}
		rawArgs := item.Arguments
		if strings.TrimSpace(rawArgs) == "" {
			rawArgs = fc.argsBuf.String()
		}
		return emitCompletedFuncCall(fc, rawArgs, st.emit)

	case responses.ResponseFunctionWebSearch:
		inputObj := map[string]any{}
		var sources []string
		switch act := item.Action.AsAny().(type) {
		case responses.ResponseFunctionWebSearchActionSearch:
			if act.Query != "" {
				inputObj["query"] = act.Query
			}
			if len(act.Queries) > 0 {
				inputObj["queries"] = act.Queries
			}
			for _, src := range act.Sources {
				if src.URL != "" {
					sources = append(sources, src.URL)
				}
			}
		case responses.ResponseFunctionWebSearchActionOpenPage:
			if act.URL != "" {
				inputObj["url"] = act.URL
				sources = append(sources, act.URL)
			}
		case responses.ResponseFunctionWebSearchActionFind:
			if act.URL != "" {
				inputObj["url"] = act.URL
			}
			if act.Pattern != "" {
				inputObj["pattern"] = act.Pattern
			}
		}
		rawIn, err := json.Marshal(inputObj)
		if err != nil {
			return err
		}
		if err := st.emit(stream.ToolInputAvailableChunk{
			ToolCallID:       item.ID,
			ToolName:         "web_search",
			Input:            rawIn,
			ProviderExecuted: true,
		}); err != nil {
			return err
		}
		if item.Status == responses.ResponseFunctionWebSearchStatusFailed {
			return st.emit(stream.ToolOutputErrorChunk{
				ToolCallID:       item.ID,
				ErrorText:        "web search failed",
				ProviderExecuted: true,
			})
		}
		outObj := map[string]any{
			"status":  string(item.Status),
			"sources": sources,
		}
		rawOut, err := json.Marshal(outObj)
		if err != nil {
			return err
		}
		if err := st.emit(stream.ToolOutputAvailableChunk{
			ToolCallID:       item.ID,
			Output:           rawOut,
			ProviderExecuted: true,
		}); err != nil {
			return err
		}
		for _, srcURL := range sources {
			if err := st.emitSource(srcURL, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

func emitCompletedFuncCall(fc *activeFuncCall, rawArgs string, emit func(stream.Chunk) error) error {
	fc.completed = true
	parsed, err := core.ParseJSONValue(rawArgs)
	if err != nil {
		return emit(stream.ToolInputErrorChunk{
			ToolCallID: fc.callID,
			ToolName:   fc.name,
			ErrorText:  err.Error(),
		})
	}
	return emit(stream.ToolInputAvailableChunk{
		ToolCallID: fc.callID,
		ToolName:   fc.name,
		Input:      parsed,
	})
}

func buildParams(req core.StepRequest) (responses.ResponseNewParams, error) {
	items, err := buildInputItems(req.History, req.LoadAttachment)
	if err != nil {
		return responses.ResponseNewParams{}, err
	}

	params := responses.ResponseNewParams{
		Model: shared.ResponsesModel(req.Model),
		Input: responses.ResponseNewParamsInputUnion{
			OfInputItemList: items,
		},
		Store: param.NewOpt(false),
	}

	if strings.TrimSpace(req.System) != "" {
		params.Instructions = param.NewOpt(req.System)
	}
	if req.Options.MaxTokens > 0 {
		params.MaxOutputTokens = param.NewOpt(int64(req.Options.MaxTokens))
	}
	if req.Options.Temperature != nil {
		params.Temperature = param.NewOpt(*req.Options.Temperature)
	}
	if effort := strings.ToLower(strings.TrimSpace(req.Options.ReasoningEffort)); effort != "" && effort != "none" {
		params.Reasoning = shared.ReasoningParam{
			Effort:  shared.ReasoningEffort(effort),
			Summary: shared.ReasoningSummaryAuto,
		}
		params.Include = append(params.Include, responses.ResponseIncludableReasoningEncryptedContent)
	}

	var tools []responses.ToolUnionParam
	for _, spec := range req.Tools {
		fn := responses.FunctionToolParam{
			Name:       spec.Name,
			Parameters: core.ParseJSONObject(spec.InputSchema),
			Strict:     param.NewOpt(false),
		}
		if spec.Description != "" {
			fn.Description = param.NewOpt(spec.Description)
		}
		tools = append(tools, responses.ToolUnionParam{OfFunction: &fn})
	}
	if core.HasNativeTool(req.NativeTools, core.NativeWebSearch) {
		tools = append(tools, responses.ToolParamOfWebSearchPreview(responses.WebSearchPreviewToolTypeWebSearchPreview))
	}
	if len(tools) > 0 {
		params.Tools = tools
	}

	return params, nil
}

func buildInputItems(history []domain.Message, loader core.AttachmentLoader) (responses.ResponseInputParam, error) {
	var items responses.ResponseInputParam

	for _, msg := range history {
		switch msg.Role {
		case domain.RoleUser:
			content, err := buildUserContent(msg.Parts, loader)
			if err != nil {
				return nil, err
			}
			if len(content) > 0 {
				items = append(items, responses.ResponseInputItemParamOfMessage(content, responses.EasyInputMessageRoleUser))
			}

		case domain.RoleAssistant:
			var textBuf strings.Builder
			flushText := func() {
				if textBuf.Len() == 0 {
					return
				}
				items = append(items, responses.ResponseInputItemParamOfMessage(textBuf.String(), responses.EasyInputMessageRoleAssistant))
				textBuf.Reset()
			}

			for _, p := range msg.Parts {
				switch v := p.(type) {
				case domain.StepStartPart:
					flushText()

				case domain.ReasoningPart:
					enc, hasEnc := core.ProviderMetaString(v.ProviderMetadata, providerMetaKey, "encryptedContent")
					if !hasEnc {
						continue
					}
					flushText()
					itemID, ok := core.ProviderMetaString(v.ProviderMetadata, providerMetaKey, "itemId")
					if !ok {
						itemID = v.ID
					}
					summary := []responses.ResponseReasoningItemSummaryParam{}
					if v.Text != "" {
						summary = append(summary, responses.ResponseReasoningItemSummaryParam{Text: v.Text})
					}
					items = append(items, responses.ResponseInputItemUnionParam{
						OfReasoning: &responses.ResponseReasoningItemParam{
							ID:               itemID,
							EncryptedContent: param.NewOpt(enc),
							Summary:          summary,
						},
					})

				case domain.TextPart:
					textBuf.WriteString(v.Text)

				case domain.ArtifactPart:
					if textBuf.Len() > 0 {
						textBuf.WriteString("\n")
					}
					textBuf.WriteString(core.FormatArtifactReference(v))

				case domain.ToolPart:
					if v.ProviderExecuted || v.State == domain.ToolInputStreaming {
						continue
					}
					flushText()
					argsStr := "{}"
					if len(v.Input) > 0 {
						argsStr = string(v.Input)
					}
					items = append(items, responses.ResponseInputItemParamOfFunctionCall(argsStr, v.ToolCallID, v.ToolName))
					if resultText, _ := core.FormatToolResultText(v); resultText != "" || v.State == domain.ToolOutputAvailable || v.State == domain.ToolOutputError || v.State == domain.ToolOutputDenied {
						items = append(items, responses.ResponseInputItemUnionParam{
							OfFunctionCallOutput: &responses.ResponseInputItemFunctionCallOutputParam{
								CallID: param.NewOpt(v.ToolCallID),
								Output: responses.ResponseInputItemFunctionCallOutputOutputUnionParam{
									OfString: param.NewOpt(resultText),
								},
							},
						})
					}
				}
			}
			flushText()
		}
	}

	return items, nil
}

func buildUserContent(parts []domain.Part, loader core.AttachmentLoader) (responses.ResponseInputMessageContentListParam, error) {
	var content responses.ResponseInputMessageContentListParam
	for _, p := range parts {
		switch v := p.(type) {
		case domain.TextPart:
			if v.Text != "" {
				content = append(content, responses.ResponseInputContentParamOfInputText(v.Text))
			}

		case domain.ArtifactPart:
			content = append(content, responses.ResponseInputContentParamOfInputText(core.FormatArtifactReference(v)))

		case domain.FilePart:
			mediaType, data, err := core.LoadFileData(loader, v)
			if err != nil {
				return nil, err
			}
			dataURL := fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(data))
			switch {
			case core.IsImageMediaType(mediaType):
				content = append(content, responses.ResponseInputContentUnionParam{
					OfInputImage: &responses.ResponseInputImageParam{
						Detail:   responses.ResponseInputImageDetailAuto,
						ImageURL: param.NewOpt(dataURL),
					},
				})
			case core.IsPDFMediaType(mediaType):
				filename := v.Filename
				if filename == "" {
					filename = "document.pdf"
				}
				content = append(content, responses.ResponseInputContentUnionParam{
					OfInputFile: &responses.ResponseInputFileParam{
						FileData: param.NewOpt(dataURL),
						Filename: param.NewOpt(filename),
					},
				})
			default:
				return nil, fmt.Errorf("openai responses: unsupported attachment media type %q", mediaType)
			}
		}
	}
	return content, nil
}

// explain adds what the server said to an API error, which the SDK leaves out
// of the error's text: "402 Payment Required" alone does not say why.
func explain(err error) error {
	var apiErr *sdk.Error
	if errors.As(err, &apiErr) {
		if msg := strings.TrimSpace(apiErr.Message); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
	}
	return err
}
