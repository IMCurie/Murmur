package openaichat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	sdk "github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/packages/param"
	"github.com/openai/openai-go/v3/shared"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider/core"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

type Adapter struct {
	cfg    domain.ProviderConfig
	client sdk.Client
}

func New(cfg domain.ProviderConfig, apiKey string) (core.Adapter, error) {
	baseURL := core.ResolveBaseURL(cfg)
	if cfg.Kind == domain.ProviderOpenAICompatible && baseURL == "" {
		return nil, fmt.Errorf("provider: baseURL is required for %q", cfg.Kind)
	}
	if err := core.ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}

	effectiveKey := apiKey
	if effectiveKey == "" && cfg.Kind == domain.ProviderOllama {
		effectiveKey = "ollama"
	}

	opts := []option.RequestOption{
		option.WithAPIKey(effectiveKey),
		option.WithMaxRetries(0),
	}
	if apiKey == "" && cfg.Kind == domain.ProviderOllama {
		opts = append(opts, option.WithHeaderDel("Authorization"))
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
		return fmt.Errorf("%s validate: %w", a.cfg.Kind, err)
	}
	return nil
}

func (a *Adapter) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	page, err := a.client.Models.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s list models: %w", a.cfg.Kind, err)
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
				Caps:          inferModelCaps(a.cfg.Kind, m.ID),
				Enabled:       true,
			})
		}
		page, err = page.GetNextPage()
		if err != nil {
			return nil, fmt.Errorf("%s list models page: %w", a.cfg.Kind, err)
		}
	}
	return out, nil
}

func inferContextWindow(modelID string) int {
	lower := strings.ToLower(modelID)
	switch {
	case strings.Contains(lower, "deepseek"):
		return 128000
	case strings.Contains(lower, "claude"):
		return 200000
	case strings.Contains(lower, "gemini"):
		return 1000000
	default:
		return 128000
	}
}

func inferModelCaps(kind domain.ProviderKind, modelID string) domain.ModelCaps {
	lower := strings.ToLower(modelID)
	isReasoning := strings.Contains(lower, "reasoner") ||
		strings.Contains(lower, "r1") ||
		strings.Contains(lower, "qwq") ||
		strings.Contains(lower, "thinking")
	hasVision := strings.Contains(lower, "vision") ||
		strings.Contains(lower, "vl") ||
		strings.Contains(lower, "gpt-4") ||
		strings.Contains(lower, "gpt-5") ||
		strings.Contains(lower, "claude") ||
		strings.Contains(lower, "gemini") ||
		strings.Contains(lower, "llava") ||
		kind == domain.ProviderOpenRouter
	return domain.ModelCaps{
		Vision:          hasVision,
		PDF:             false,
		Reasoning:       isReasoning,
		Tools:           true,
		NativeWebSearch: false,
	}
}

type streamedToolCall struct {
	index   int64
	id      string
	name    string
	started bool
	argsBuf strings.Builder
}

func (a *Adapter) Step(ctx context.Context, req core.StepRequest, emit func(stream.Chunk) error) (core.StepResult, error) {
	params, err := buildParams(a.cfg.Kind, req)
	if err != nil {
		return core.StepResult{Finish: core.FinishError}, err
	}

	s := a.client.Chat.Completions.NewStreaming(ctx, params)
	defer s.Close()

	const (
		reasoningID = "reasoning_0"
		textID      = "text_0"
	)

	reasoningOpen := false
	textOpen := false
	toolCalls := make(map[int64]*streamedToolCall)
	var usage domain.Usage
	finish := core.FinishOther

	closeReasoning := func() error {
		if !reasoningOpen {
			return nil
		}
		reasoningOpen = false
		return emit(stream.ReasoningEndChunk{ID: reasoningID})
	}
	closeText := func() error {
		if !textOpen {
			return nil
		}
		textOpen = false
		return emit(stream.TextEndChunk{ID: textID})
	}

	for s.Next() {
		chunk := s.Current()
		if chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0 {
			usage = domain.Usage{
				InputTokens:  int(chunk.Usage.PromptTokens),
				OutputTokens: int(chunk.Usage.CompletionTokens),
			}
		}

		for _, choice := range chunk.Choices {
			if reasoningDelta := extractReasoningDelta(choice.Delta); reasoningDelta != "" {
				if !reasoningOpen {
					reasoningOpen = true
					if err := emit(stream.ReasoningStartChunk{ID: reasoningID}); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
				}
				if err := emit(stream.ReasoningDeltaChunk{ID: reasoningID, Delta: reasoningDelta}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}

			if choice.Delta.Content != "" {
				if err := closeReasoning(); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				if !textOpen {
					textOpen = true
					if err := emit(stream.TextStartChunk{ID: textID}); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
				}
				if err := emit(stream.TextDeltaChunk{ID: textID, Delta: choice.Delta.Content}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}

			for _, tcDelta := range choice.Delta.ToolCalls {
				if err := closeReasoning(); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				if err := closeText(); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				tc, ok := toolCalls[tcDelta.Index]
				if !ok {
					tc = &streamedToolCall{index: tcDelta.Index}
					toolCalls[tcDelta.Index] = tc
				}
				if tcDelta.ID != "" {
					tc.id = tcDelta.ID
				}
				if tcDelta.Function.Name != "" {
					tc.name += tcDelta.Function.Name
				}
				if !tc.started && tc.name != "" {
					if tc.id == "" {
						tc.id = fmt.Sprintf("call_%d", tc.index)
					}
					tc.started = true
					if err := emit(stream.ToolInputStartChunk{
						ToolCallID: tc.id,
						ToolName:   tc.name,
					}); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
				}
				if tcDelta.Function.Arguments != "" {
					tc.argsBuf.WriteString(tcDelta.Function.Arguments)
					if tc.started {
						if err := emit(stream.ToolInputDeltaChunk{
							ToolCallID:     tc.id,
							InputTextDelta: tcDelta.Function.Arguments,
						}); err != nil {
							return core.StepResult{Finish: core.FinishError, Usage: usage}, err
						}
					}
				}
			}

			if choice.FinishReason != "" {
				finish = mapFinishReason(choice.FinishReason)
			}
		}
	}

	if err := s.Err(); err != nil {
		if ctx.Err() != nil {
			return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
		}
		return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("%s stream: %w", a.cfg.Kind, err)
	}
	if ctx.Err() != nil {
		return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
	}

	if err := closeReasoning(); err != nil {
		return core.StepResult{Finish: core.FinishError, Usage: usage}, err
	}
	if err := closeText(); err != nil {
		return core.StepResult{Finish: core.FinishError, Usage: usage}, err
	}

	if len(toolCalls) > 0 {
		indices := make([]int64, 0, len(toolCalls))
		for idx := range toolCalls {
			indices = append(indices, idx)
		}
		sort.Slice(indices, func(i, j int) bool { return indices[i] < indices[j] })
		for _, idx := range indices {
			tc := toolCalls[idx]
			if tc.id == "" {
				tc.id = fmt.Sprintf("call_%d", tc.index)
			}
			if !tc.started {
				if err := emit(stream.ToolInputStartChunk{
					ToolCallID: tc.id,
					ToolName:   tc.name,
				}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}
			parsed, err := core.ParseJSONValue(tc.argsBuf.String())
			if err != nil {
				if emitErr := emit(stream.ToolInputErrorChunk{
					ToolCallID: tc.id,
					ToolName:   tc.name,
					ErrorText:  err.Error(),
				}); emitErr != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, emitErr
				}
				continue
			}
			if err := emit(stream.ToolInputAvailableChunk{
				ToolCallID: tc.id,
				ToolName:   tc.name,
				Input:      parsed,
			}); err != nil {
				return core.StepResult{Finish: core.FinishError, Usage: usage}, err
			}
		}
		if finish == core.FinishOther || finish == core.FinishStop {
			finish = core.FinishToolCalls
		}
	}

	return core.StepResult{
		Finish: finish,
		Usage:  usage,
	}, nil
}

func extractReasoningDelta(delta sdk.ChatCompletionChunkChoiceDelta) string {
	raw := delta.RawJSON()
	if raw == "" {
		return ""
	}
	var extra struct {
		ReasoningContent string `json:"reasoning_content"`
		Reasoning        string `json:"reasoning"`
	}
	if err := json.Unmarshal([]byte(raw), &extra); err != nil {
		return ""
	}
	if extra.ReasoningContent != "" {
		return extra.ReasoningContent
	}
	return extra.Reasoning
}

func mapFinishReason(reason string) core.FinishReason {
	switch reason {
	case "stop":
		return core.FinishStop
	case "tool_calls", "function_call":
		return core.FinishToolCalls
	case "length":
		return core.FinishLength
	case "content_filter":
		return core.FinishContentFilter
	default:
		return core.FinishOther
	}
}

func buildParams(kind domain.ProviderKind, req core.StepRequest) (sdk.ChatCompletionNewParams, error) {
	msgs, err := buildMessages(req.System, req.History, req.LoadAttachment)
	if err != nil {
		return sdk.ChatCompletionNewParams{}, err
	}

	params := sdk.ChatCompletionNewParams{
		Model:    shared.ChatModel(req.Model),
		Messages: msgs,
		StreamOptions: sdk.ChatCompletionStreamOptionsParam{
			IncludeUsage: param.NewOpt(true),
		},
	}

	if req.Options.MaxTokens > 0 {
		params.MaxTokens = param.NewOpt(int64(req.Options.MaxTokens))
	}
	if req.Options.Temperature != nil {
		params.Temperature = param.NewOpt(*req.Options.Temperature)
	}
	if effort := strings.ToLower(strings.TrimSpace(req.Options.ReasoningEffort)); effort != "" && effort != "none" && kind != domain.ProviderOllama {
		params.ReasoningEffort = shared.ReasoningEffort(effort)
	}

	if len(req.Tools) > 0 {
		tools := make([]sdk.ChatCompletionToolUnionParam, 0, len(req.Tools))
		for _, spec := range req.Tools {
			fn := shared.FunctionDefinitionParam{
				Name:       spec.Name,
				Parameters: shared.FunctionParameters(core.ParseJSONObject(spec.InputSchema)),
			}
			if spec.Description != "" {
				fn.Description = param.NewOpt(spec.Description)
			}
			tools = append(tools, sdk.ChatCompletionFunctionTool(fn))
		}
		params.Tools = tools
	}

	return params, nil
}

func buildMessages(system string, history []domain.Message, loader core.AttachmentLoader) ([]sdk.ChatCompletionMessageParamUnion, error) {
	var msgs []sdk.ChatCompletionMessageParamUnion
	if strings.TrimSpace(system) != "" {
		msgs = append(msgs, sdk.SystemMessage(system))
	}

	for _, msg := range history {
		switch msg.Role {
		case domain.RoleUser:
			userMsg, ok, err := buildUserMessage(msg.Parts, loader)
			if err != nil {
				return nil, err
			}
			if ok {
				msgs = append(msgs, userMsg)
			}

		case domain.RoleAssistant:
			var textBuf strings.Builder
			var toolCalls []sdk.ChatCompletionMessageToolCallUnionParam
			var toolMsgs []sdk.ChatCompletionMessageParamUnion

			flushStep := func() {
				if textBuf.Len() > 0 || len(toolCalls) > 0 {
					assistant := &sdk.ChatCompletionAssistantMessageParam{
						ToolCalls: toolCalls,
					}
					if textBuf.Len() > 0 {
						assistant.Content = sdk.ChatCompletionAssistantMessageParamContentUnion{
							OfString: param.NewOpt(textBuf.String()),
						}
					}
					msgs = append(msgs, sdk.ChatCompletionMessageParamUnion{
						OfAssistant: assistant,
					})
					textBuf.Reset()
					toolCalls = nil
				}
				if len(toolMsgs) > 0 {
					msgs = append(msgs, toolMsgs...)
					toolMsgs = nil
				}
			}

			for _, p := range msg.Parts {
				switch v := p.(type) {
				case domain.StepStartPart:
					flushStep()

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
					argsStr := "{}"
					if len(v.Input) > 0 {
						argsStr = string(v.Input)
					}
					toolCalls = append(toolCalls, sdk.ChatCompletionMessageToolCallUnionParam{
						OfFunction: &sdk.ChatCompletionMessageFunctionToolCallParam{
							ID: v.ToolCallID,
							Function: sdk.ChatCompletionMessageFunctionToolCallFunctionParam{
								Name:      v.ToolName,
								Arguments: argsStr,
							},
						},
					})
					if resultText, _ := core.FormatToolResultText(v); resultText != "" || v.State == domain.ToolOutputAvailable || v.State == domain.ToolOutputError || v.State == domain.ToolOutputDenied {
						toolMsgs = append(toolMsgs, sdk.ToolMessage(resultText, v.ToolCallID))
					}
				}
			}
			flushStep()
		}
	}

	return msgs, nil
}

func buildUserMessage(parts []domain.Part, loader core.AttachmentLoader) (sdk.ChatCompletionMessageParamUnion, bool, error) {
	hasFiles := false
	for _, p := range parts {
		if _, ok := p.(domain.FilePart); ok {
			hasFiles = true
			break
		}
	}

	if !hasFiles {
		var sb strings.Builder
		for _, p := range parts {
			switch v := p.(type) {
			case domain.TextPart:
				sb.WriteString(v.Text)
			case domain.ArtifactPart:
				if sb.Len() > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(core.FormatArtifactReference(v))
			}
		}
		if sb.Len() == 0 {
			return sdk.ChatCompletionMessageParamUnion{}, false, nil
		}
		return sdk.UserMessage(sb.String()), true, nil
	}

	var content []sdk.ChatCompletionContentPartUnionParam
	for _, p := range parts {
		switch v := p.(type) {
		case domain.TextPart:
			if v.Text != "" {
				content = append(content, sdk.TextContentPart(v.Text))
			}
		case domain.ArtifactPart:
			content = append(content, sdk.TextContentPart(core.FormatArtifactReference(v)))
		case domain.FilePart:
			mediaType, data, err := core.LoadFileData(loader, v)
			if err != nil {
				return sdk.ChatCompletionMessageParamUnion{}, false, err
			}
			dataURL := fmt.Sprintf("data:%s;base64,%s", mediaType, base64.StdEncoding.EncodeToString(data))
			switch {
			case core.IsImageMediaType(mediaType):
				content = append(content, sdk.ImageContentPart(sdk.ChatCompletionContentPartImageImageURLParam{
					URL: dataURL,
				}))
			case core.IsPDFMediaType(mediaType):
				filename := v.Filename
				if filename == "" {
					filename = "document.pdf"
				}
				content = append(content, sdk.FileContentPart(sdk.ChatCompletionContentPartFileFileParam{
					FileData: param.NewOpt(dataURL),
					Filename: param.NewOpt(filename),
				}))
			default:
				return sdk.ChatCompletionMessageParamUnion{}, false, fmt.Errorf("openaichat: unsupported attachment media type %q", mediaType)
			}
		}
	}
	if len(content) == 0 {
		return sdk.ChatCompletionMessageParamUnion{}, false, nil
	}
	return sdk.UserMessage(content), true, nil
}
