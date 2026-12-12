package anthropic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	sdk "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/anthropics/anthropic-sdk-go/packages/param"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider/core"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

const (
	providerMetaKey  = "anthropic"
	defaultMaxTokens = 8192
)

var thinkingBudgets = map[string]int64{
	"low":    2048,
	"medium": 8192,
	"high":   16384,
	"xhigh":  32768,
	"max":    32768,
}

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
		option.WithoutEnvironmentDefaults(),
		option.WithAPIKey(apiKey),
		option.WithMaxRetries(0),
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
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
	_, err := a.client.Models.List(ctx, sdk.ModelListParams{
		Limit: param.NewOpt[int64](1),
	})
	if err != nil {
		return fmt.Errorf("anthropic validate: %w", err)
	}
	return nil
}

func (a *Adapter) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	page, err := a.client.Models.List(ctx, sdk.ModelListParams{
		Limit: param.NewOpt[int64](100),
	})
	if err != nil {
		return nil, fmt.Errorf("anthropic list models: %w", err)
	}
	var out []domain.ModelInfo
	for page != nil {
		for _, m := range page.Data {
			caps := inferModelCaps(m)
			ctxWindow := int(m.MaxInputTokens)
			if ctxWindow <= 0 {
				ctxWindow = 200000
			}
			displayName := m.DisplayName
			if displayName == "" {
				displayName = m.ID
			}
			out = append(out, domain.ModelInfo{
				Ref: domain.ModelRef{
					Provider: a.cfg.ID,
					Model:    m.ID,
				},
				DisplayName:   displayName,
				ContextWindow: ctxWindow,
				Caps:          caps,
				Enabled:       true,
			})
		}
		page, err = page.GetNextPage()
		if err != nil {
			return nil, fmt.Errorf("anthropic list models page: %w", err)
		}
	}
	return out, nil
}

func inferModelCaps(m sdk.ModelInfo) domain.ModelCaps {
	if m.JSON.Capabilities.Valid() {
		return domain.ModelCaps{
			Vision:          m.Capabilities.ImageInput.Supported,
			PDF:             m.Capabilities.PDFInput.Supported,
			Reasoning:       m.Capabilities.Thinking.Supported,
			Tools:           true,
			NativeWebSearch: m.Capabilities.ServerTools.WebSearch.Supported,
		}
	}
	return domain.ModelCaps{
		Vision:          true,
		PDF:             true,
		Reasoning:       strings.Contains(m.ID, "claude-3-7") || strings.Contains(m.ID, "claude-4") || strings.Contains(m.ID, "claude-sonnet-4") || strings.Contains(m.ID, "claude-opus-4") || strings.Contains(m.ID, "claude-haiku-4"),
		Tools:           true,
		NativeWebSearch: true,
	}
}

type activeBlockKind int

const (
	blockText activeBlockKind = iota
	blockThinking
	blockRedactedThinking
	blockToolUse
	blockServerToolUse
	blockIgnored
)

type activeBlock struct {
	kind         activeBlockKind
	id           string
	toolName     string
	signature    strings.Builder
	redactedData string
	jsonBuf      strings.Builder
	initialInput any
}

func (a *Adapter) Step(ctx context.Context, req core.StepRequest, emit func(stream.Chunk) error) (core.StepResult, error) {
	params, err := buildParams(req)
	if err != nil {
		return core.StepResult{Finish: core.FinishError}, err
	}

	s := a.client.Messages.NewStreaming(ctx, params)
	defer s.Close()

	blocks := make(map[int64]*activeBlock)
	seenSources := make(map[string]struct{})
	sourceSeq := 0
	var usage domain.Usage
	finish := core.FinishOther

	emitSource := func(urlStr, title string) error {
		if urlStr == "" {
			return nil
		}
		if _, dup := seenSources[urlStr]; dup {
			return nil
		}
		seenSources[urlStr] = struct{}{}
		sourceSeq++
		return emit(stream.SourceURLChunk{
			SourceID: fmt.Sprintf("src_%d", sourceSeq),
			URL:      urlStr,
			Title:    title,
		})
	}

	for s.Next() {
		ev := s.Current()
		switch v := ev.AsAny().(type) {
		case sdk.MessageStartEvent:
			usage.InputTokens = int(v.Message.Usage.InputTokens)
			usage.OutputTokens = int(v.Message.Usage.OutputTokens)

		case sdk.ContentBlockStartEvent:
			if err := handleBlockStart(v, blocks, emit, emitSource); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case sdk.ContentBlockDeltaEvent:
			if err := handleBlockDelta(v, blocks, emit, emitSource); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case sdk.ContentBlockStopEvent:
			if err := handleBlockStop(v, blocks, emit); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}

		case sdk.MessageDeltaEvent:
			if v.Usage.InputTokens > 0 {
				usage.InputTokens = int(v.Usage.InputTokens)
			}
			if v.Usage.OutputTokens > 0 {
				usage.OutputTokens = int(v.Usage.OutputTokens)
			}
			finish = mapStopReason(v.Delta.StopReason)
		}
	}

	if err := s.Err(); err != nil {
		if ctx.Err() != nil {
			return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
		}
		return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("anthropic stream: %w", err)
	}
	if ctx.Err() != nil {
		return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
	}

	return core.StepResult{
		Finish: finish,
		Usage:  usage,
	}, nil
}

func handleBlockStart(
	ev sdk.ContentBlockStartEvent,
	blocks map[int64]*activeBlock,
	emit func(stream.Chunk) error,
	emitSource func(urlStr, title string) error,
) error {
	idx := ev.Index
	switch cb := ev.ContentBlock.AsAny().(type) {
	case sdk.TextBlock:
		id := fmt.Sprintf("text_%d", idx)
		blocks[idx] = &activeBlock{kind: blockText, id: id}
		if err := emit(stream.TextStartChunk{ID: id}); err != nil {
			return err
		}
		if cb.Text != "" {
			if err := emit(stream.TextDeltaChunk{ID: id, Delta: cb.Text}); err != nil {
				return err
			}
		}

	case sdk.ThinkingBlock:
		id := fmt.Sprintf("reasoning_%d", idx)
		b := &activeBlock{kind: blockThinking, id: id}
		if cb.Signature != "" {
			b.signature.WriteString(cb.Signature)
		}
		blocks[idx] = b
		if err := emit(stream.ReasoningStartChunk{ID: id}); err != nil {
			return err
		}
		if cb.Thinking != "" {
			if err := emit(stream.ReasoningDeltaChunk{ID: id, Delta: cb.Thinking}); err != nil {
				return err
			}
		}

	case sdk.RedactedThinkingBlock:
		id := fmt.Sprintf("reasoning_%d", idx)
		meta := domain.Metadata{
			providerMetaKey: {"redactedData": cb.Data},
		}
		blocks[idx] = &activeBlock{
			kind:         blockRedactedThinking,
			id:           id,
			redactedData: cb.Data,
		}
		if err := emit(stream.ReasoningStartChunk{ID: id, ProviderMetadata: meta}); err != nil {
			return err
		}

	case sdk.ToolUseBlock:
		blocks[idx] = &activeBlock{
			kind:         blockToolUse,
			id:           cb.ID,
			toolName:     cb.Name,
			initialInput: cb.Input,
		}
		if err := emit(stream.ToolInputStartChunk{
			ToolCallID: cb.ID,
			ToolName:   cb.Name,
		}); err != nil {
			return err
		}

	case sdk.ServerToolUseBlock:
		blocks[idx] = &activeBlock{
			kind:         blockServerToolUse,
			id:           cb.ID,
			toolName:     string(cb.Name),
			initialInput: cb.Input,
		}
		if err := emit(stream.ToolInputStartChunk{
			ToolCallID:       cb.ID,
			ToolName:         string(cb.Name),
			ProviderExecuted: true,
		}); err != nil {
			return err
		}

	case sdk.WebSearchToolResultBlock:
		blocks[idx] = &activeBlock{kind: blockIgnored}
		if cb.Content.Type == "web_search_tool_result_error" {
			errBlock := cb.Content.AsResponseWebSearchToolResultError()
			return emit(stream.ToolOutputErrorChunk{
				ToolCallID:       cb.ToolUseID,
				ErrorText:        string(errBlock.ErrorCode),
				ProviderExecuted: true,
			})
		}
		results := cb.Content.AsWebSearchResultBlockArray()
		outputItems := make([]map[string]any, 0, len(results))
		for _, r := range results {
			outputItems = append(outputItems, map[string]any{
				"url":     r.URL,
				"title":   r.Title,
				"pageAge": r.PageAge,
			})
		}
		rawOut, err := json.Marshal(outputItems)
		if err != nil {
			return err
		}
		if err := emit(stream.ToolOutputAvailableChunk{
			ToolCallID:       cb.ToolUseID,
			Output:           rawOut,
			ProviderExecuted: true,
		}); err != nil {
			return err
		}
		for _, r := range results {
			if err := emitSource(r.URL, r.Title); err != nil {
				return err
			}
		}

	default:
		blocks[idx] = &activeBlock{kind: blockIgnored}
	}
	return nil
}

func handleBlockDelta(
	ev sdk.ContentBlockDeltaEvent,
	blocks map[int64]*activeBlock,
	emit func(stream.Chunk) error,
	emitSource func(urlStr, title string) error,
) error {
	b, ok := blocks[ev.Index]
	if !ok {
		return nil
	}
	switch d := ev.Delta.AsAny().(type) {
	case sdk.TextDelta:
		return emit(stream.TextDeltaChunk{ID: b.id, Delta: d.Text})

	case sdk.ThinkingDelta:
		return emit(stream.ReasoningDeltaChunk{ID: b.id, Delta: d.Thinking})

	case sdk.SignatureDelta:
		b.signature.WriteString(d.Signature)

	case sdk.InputJSONDelta:
		b.jsonBuf.WriteString(d.PartialJSON)
		if d.PartialJSON != "" {
			return emit(stream.ToolInputDeltaChunk{
				ToolCallID:     b.id,
				InputTextDelta: d.PartialJSON,
			})
		}

	case sdk.CitationsDelta:
		if cit, ok := d.Citation.AsAny().(sdk.CitationsWebSearchResultLocation); ok {
			return emitSource(cit.URL, cit.Title)
		}
	}
	return nil
}

func handleBlockStop(
	ev sdk.ContentBlockStopEvent,
	blocks map[int64]*activeBlock,
	emit func(stream.Chunk) error,
) error {
	b, ok := blocks[ev.Index]
	if !ok {
		return nil
	}
	delete(blocks, ev.Index)

	switch b.kind {
	case blockText:
		return emit(stream.TextEndChunk{ID: b.id})

	case blockThinking:
		var meta domain.Metadata
		if sig := b.signature.String(); sig != "" {
			meta = domain.Metadata{
				providerMetaKey: {"signature": sig},
			}
		}
		return emit(stream.ReasoningEndChunk{ID: b.id, ProviderMetadata: meta})

	case blockRedactedThinking:
		meta := domain.Metadata{
			providerMetaKey: {"redactedData": b.redactedData},
		}
		return emit(stream.ReasoningEndChunk{ID: b.id, ProviderMetadata: meta})

	case blockToolUse, blockServerToolUse:
		providerExecuted := b.kind == blockServerToolUse
		rawInput, err := resolveToolInput(b.jsonBuf.String(), b.initialInput)
		if err != nil {
			return emit(stream.ToolInputErrorChunk{
				ToolCallID:       b.id,
				ToolName:         b.toolName,
				ErrorText:        err.Error(),
				ProviderExecuted: providerExecuted,
			})
		}
		return emit(stream.ToolInputAvailableChunk{
			ToolCallID:       b.id,
			ToolName:         b.toolName,
			Input:            rawInput,
			ProviderExecuted: providerExecuted,
		})
	}
	return nil
}

func resolveToolInput(streamed string, initial any) (json.RawMessage, error) {
	if strings.TrimSpace(streamed) != "" {
		return core.ParseJSONValue(streamed)
	}
	if initial != nil {
		b, err := json.Marshal(initial)
		if err != nil {
			return nil, fmt.Errorf("marshal tool input: %w", err)
		}
		return b, nil
	}
	return json.RawMessage(`{}`), nil
}

func mapStopReason(reason sdk.StopReason) core.FinishReason {
	switch reason {
	case sdk.StopReasonEndTurn, sdk.StopReasonStopSequence:
		return core.FinishStop
	case sdk.StopReasonToolUse:
		return core.FinishToolCalls
	case sdk.StopReasonMaxTokens:
		return core.FinishLength
	case sdk.StopReasonRefusal:
		return core.FinishContentFilter
	default:
		return core.FinishOther
	}
}

func buildParams(req core.StepRequest) (sdk.MessageNewParams, error) {
	msgs, err := buildMessages(req.History, req.LoadAttachment)
	if err != nil {
		return sdk.MessageNewParams{}, err
	}

	maxTokens := int64(req.Options.MaxTokens)
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}

	params := sdk.MessageNewParams{
		Model:     sdk.Model(req.Model),
		MaxTokens: maxTokens,
		Messages:  msgs,
	}

	if strings.TrimSpace(req.System) != "" {
		params.System = []sdk.TextBlockParam{{Text: req.System}}
	}

	thinkingEnabled := false
	if effort := strings.ToLower(strings.TrimSpace(req.Options.ReasoningEffort)); effort != "" && effort != "none" {
		budget, ok := thinkingBudgets[effort]
		if !ok {
			budget = thinkingBudgets["medium"]
		}
		if params.MaxTokens <= budget {
			params.MaxTokens = budget + 4096
		}
		params.Thinking = sdk.ThinkingConfigParamOfEnabled(budget)
		thinkingEnabled = true
	}

	if req.Options.Temperature != nil && !thinkingEnabled {
		params.Temperature = param.NewOpt(*req.Options.Temperature)
	}

	var tools []sdk.ToolUnionParam
	for _, spec := range req.Tools {
		tools = append(tools, buildToolParam(spec))
	}
	if core.HasNativeTool(req.NativeTools, core.NativeWebSearch) {
		tools = append(tools, sdk.ToolUnionParam{
			OfWebSearchTool20250305: &sdk.WebSearchTool20250305Param{},
		})
	}
	if len(tools) > 0 {
		params.Tools = tools
	}

	return params, nil
}

func buildToolParam(spec core.ToolSpec) sdk.ToolUnionParam {
	schemaObj := core.ParseJSONObject(spec.InputSchema)
	inputSchema := sdk.ToolInputSchemaParam{
		Properties: schemaObj["properties"],
	}
	if reqRaw, ok := schemaObj["required"].([]any); ok {
		required := make([]string, 0, len(reqRaw))
		for _, item := range reqRaw {
			if s, ok := item.(string); ok {
				required = append(required, s)
			}
		}
		inputSchema.Required = required
	}
	extras := make(map[string]any)
	for k, v := range schemaObj {
		if k == "type" || k == "properties" || k == "required" {
			continue
		}
		extras[k] = v
	}
	if len(extras) > 0 {
		inputSchema.ExtraFields = extras
	}

	tool := sdk.ToolParam{
		Name:        spec.Name,
		InputSchema: inputSchema,
	}
	if spec.Description != "" {
		tool.Description = param.NewOpt(spec.Description)
	}
	return sdk.ToolUnionParam{OfTool: &tool}
}

func buildMessages(history []domain.Message, loader core.AttachmentLoader) ([]sdk.MessageParam, error) {
	var out []sdk.MessageParam
	appendTurn := func(role sdk.MessageParamRole, blocks []sdk.ContentBlockParamUnion) {
		if len(blocks) == 0 {
			return
		}
		if len(out) > 0 && out[len(out)-1].Role == role {
			out[len(out)-1].Content = append(out[len(out)-1].Content, blocks...)
			return
		}
		out = append(out, sdk.MessageParam{
			Role:    role,
			Content: blocks,
		})
	}

	for _, msg := range history {
		switch msg.Role {
		case domain.RoleUser:
			blocks, err := buildUserBlocks(msg.Parts, loader)
			if err != nil {
				return nil, err
			}
			appendTurn(sdk.MessageParamRoleUser, blocks)

		case domain.RoleAssistant:
			var assistantBlocks []sdk.ContentBlockParamUnion
			var toolResults []sdk.ContentBlockParamUnion

			flushStep := func() {
				if len(assistantBlocks) > 0 {
					appendTurn(sdk.MessageParamRoleAssistant, assistantBlocks)
					assistantBlocks = nil
				}
				if len(toolResults) > 0 {
					appendTurn(sdk.MessageParamRoleUser, toolResults)
					toolResults = nil
				}
			}

			for _, p := range msg.Parts {
				switch v := p.(type) {
				case domain.StepStartPart:
					flushStep()

				case domain.TextPart:
					if v.Text != "" {
						assistantBlocks = append(assistantBlocks, sdk.NewTextBlock(v.Text))
					}

				case domain.ReasoningPart:
					if redacted, ok := core.ProviderMetaString(v.ProviderMetadata, providerMetaKey, "redactedData"); ok {
						assistantBlocks = append(assistantBlocks, sdk.NewRedactedThinkingBlock(redacted))
					} else if sig, ok := core.ProviderMetaString(v.ProviderMetadata, providerMetaKey, "signature"); ok {
						assistantBlocks = append(assistantBlocks, sdk.NewThinkingBlock(sig, v.Text))
					}

				case domain.ArtifactPart:
					assistantBlocks = append(assistantBlocks, sdk.NewTextBlock(core.FormatArtifactReference(v)))

				case domain.ToolPart:
					if v.ProviderExecuted {
						continue
					}
					if v.State == domain.ToolInputStreaming {
						continue
					}
					input := core.ParseJSONObject(v.Input)
					assistantBlocks = append(assistantBlocks, sdk.NewToolUseBlock(v.ToolCallID, input, v.ToolName))
					if resultText, isErr := core.FormatToolResultText(v); resultText != "" || v.State == domain.ToolOutputAvailable || v.State == domain.ToolOutputError || v.State == domain.ToolOutputDenied {
						toolResults = append(toolResults, sdk.NewToolResultBlock(v.ToolCallID, resultText, isErr))
					}
				}
			}
			flushStep()
		}
	}

	return out, nil
}

func buildUserBlocks(parts []domain.Part, loader core.AttachmentLoader) ([]sdk.ContentBlockParamUnion, error) {
	var blocks []sdk.ContentBlockParamUnion
	for _, p := range parts {
		switch v := p.(type) {
		case domain.TextPart:
			if v.Text != "" {
				blocks = append(blocks, sdk.NewTextBlock(v.Text))
			}

		case domain.ArtifactPart:
			blocks = append(blocks, sdk.NewTextBlock(core.FormatArtifactReference(v)))

		case domain.FilePart:
			mediaType, data, err := core.LoadFileData(loader, v)
			if err != nil {
				return nil, err
			}
			encoded := base64.StdEncoding.EncodeToString(data)
			switch {
			case core.IsImageMediaType(mediaType):
				blocks = append(blocks, sdk.NewImageBlockBase64(mediaType, encoded))
			case core.IsPDFMediaType(mediaType):
				blocks = append(blocks, sdk.NewDocumentBlock(sdk.Base64PDFSourceParam{
					Data: encoded,
				}))
			default:
				return nil, fmt.Errorf("anthropic: unsupported attachment media type %q", mediaType)
			}
		}
	}
	return blocks, nil
}
