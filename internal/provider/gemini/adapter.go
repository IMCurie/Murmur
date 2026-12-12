package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"google.golang.org/genai"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider/core"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

const providerMetaKey = "google"

var thinkingBudgets = map[string]int32{
	"low":    2048,
	"medium": 8192,
	"high":   16384,
	"xhigh":  24576,
	"max":    24576,
}

type Adapter struct {
	cfg    domain.ProviderConfig
	client *genai.Client
}

func New(cfg domain.ProviderConfig, apiKey string) (core.Adapter, error) {
	baseURL := core.ResolveBaseURL(cfg)
	if err := core.ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}

	headers := make(http.Header)
	for k, v := range cfg.Headers {
		headers.Set(k, v)
	}

	httpOpts := genai.HTTPOptions{
		APIVersion: "v1beta",
		Headers:    headers,
		RetryOptions: &genai.HTTPRetryOptions{
			Attempts: genai.Ptr[int32](1),
		},
	}
	if baseURL != "" {
		httpOpts.BaseURL = baseURL
	}

	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:      apiKey,
		Backend:     genai.BackendGeminiAPI,
		HTTPOptions: httpOpts,
	})
	if err != nil {
		return nil, fmt.Errorf("gemini client: %w", err)
	}

	return &Adapter{
		cfg:    cfg,
		client: client,
	}, nil
}

func (a *Adapter) Validate(ctx context.Context) error {
	_, err := a.client.Models.List(ctx, &genai.ListModelsConfig{
		PageSize: 1,
	})
	if err != nil {
		return fmt.Errorf("gemini validate: %w", err)
	}
	return nil
}

func (a *Adapter) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	page, err := a.client.Models.List(ctx, &genai.ListModelsConfig{
		PageSize: 100,
	})
	if err != nil {
		return nil, fmt.Errorf("gemini list models: %w", err)
	}

	var out []domain.ModelInfo
	for {
		for _, m := range page.Items {
			if m == nil {
				continue
			}
			if len(m.SupportedActions) > 0 && !supportsGenerateContent(m.SupportedActions) {
				continue
			}
			modelID := strings.TrimPrefix(m.Name, "models/")
			displayName := m.DisplayName
			if displayName == "" {
				displayName = modelID
			}
			ctxWindow := int(m.InputTokenLimit)
			if ctxWindow <= 0 {
				ctxWindow = 1048576
			}
			out = append(out, domain.ModelInfo{
				Ref: domain.ModelRef{
					Provider: a.cfg.ID,
					Model:    modelID,
				},
				DisplayName:   displayName,
				ContextWindow: ctxWindow,
				Caps: domain.ModelCaps{
					Vision:          true,
					PDF:             true,
					Reasoning:       m.Thinking || strings.Contains(strings.ToLower(modelID), "2.5") || strings.Contains(strings.ToLower(modelID), "thinking"),
					Tools:           true,
					NativeWebSearch: true,
				},
				Enabled: true,
			})
		}
		if page.NextPageToken == "" {
			break
		}
		page, err = page.Next(ctx)
		if errors.Is(err, genai.ErrPageDone) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("gemini list models page: %w", err)
		}
	}

	return out, nil
}

func supportsGenerateContent(actions []string) bool {
	for _, a := range actions {
		if a == "generateContent" || a == "streamGenerateContent" {
			return true
		}
	}
	return false
}

func (a *Adapter) Step(ctx context.Context, req core.StepRequest, emit func(stream.Chunk) error) (core.StepResult, error) {
	contents, err := buildContents(req.History, req.LoadAttachment)
	if err != nil {
		return core.StepResult{Finish: core.FinishError}, err
	}
	config := buildConfig(req)

	var (
		usage             domain.Usage
		finish            = core.FinishOther
		reasoningOpen     bool
		reasoningSeq      int
		reasoningID       string
		reasoningSig      string
		textOpen          bool
		textSeq           int
		textID            string
		textSig           string
		callSeq           int
		hasFunctionCalls  bool
		searchToolEmitted bool
		seenSources       = make(map[string]struct{})
		sourceSeq         int
	)

	closeReasoning := func() error {
		if !reasoningOpen {
			return nil
		}
		reasoningOpen = false
		var meta domain.Metadata
		if reasoningSig != "" {
			meta = domain.Metadata{providerMetaKey: {"thoughtSignature": reasoningSig}}
			reasoningSig = ""
		}
		return emit(stream.ReasoningEndChunk{ID: reasoningID, ProviderMetadata: meta})
	}

	closeText := func() error {
		if !textOpen {
			return nil
		}
		textOpen = false
		var meta domain.Metadata
		if textSig != "" {
			meta = domain.Metadata{providerMetaKey: {"thoughtSignature": textSig}}
			textSig = ""
		}
		return emit(stream.TextEndChunk{ID: textID, ProviderMetadata: meta})
	}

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

	for resp, err := range a.client.Models.GenerateContentStream(ctx, req.Model, contents, config) {
		if err != nil {
			if ctx.Err() != nil {
				return core.StepResult{Finish: core.FinishOther, Usage: usage}, ctx.Err()
			}
			return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("gemini stream: %w", err)
		}
		if resp == nil {
			continue
		}

		if resp.UsageMetadata != nil {
			usage = domain.Usage{
				InputTokens:  int(resp.UsageMetadata.PromptTokenCount),
				OutputTokens: int(resp.UsageMetadata.CandidatesTokenCount + resp.UsageMetadata.ThoughtsTokenCount),
			}
		}

		if len(resp.Candidates) == 0 {
			continue
		}
		cand := resp.Candidates[0]
		if cand == nil {
			continue
		}

		if cand.Content != nil {
			for _, part := range cand.Content.Parts {
				if part == nil {
					continue
				}
				encodedSig := ""
				if len(part.ThoughtSignature) > 0 {
					encodedSig = base64.StdEncoding.EncodeToString(part.ThoughtSignature)
				}

				switch {
				case part.Thought:
					if err := closeText(); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
					if !reasoningOpen {
						reasoningID = fmt.Sprintf("reasoning_%d", reasoningSeq)
						reasoningSeq++
						reasoningOpen = true
						if err := emit(stream.ReasoningStartChunk{ID: reasoningID}); err != nil {
							return core.StepResult{Finish: core.FinishError, Usage: usage}, err
						}
					}
					if encodedSig != "" {
						reasoningSig = encodedSig
					}
					if part.Text != "" {
						if err := emit(stream.ReasoningDeltaChunk{ID: reasoningID, Delta: part.Text}); err != nil {
							return core.StepResult{Finish: core.FinishError, Usage: usage}, err
						}
					}

				case part.FunctionCall != nil:
					if err := closeReasoning(); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
					if err := closeText(); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
					hasFunctionCalls = true
					callID := part.FunctionCall.ID
					if callID == "" {
						callID = fmt.Sprintf("call_%d", callSeq)
					}
					callSeq++

					args := part.FunctionCall.Args
					if args == nil {
						args = map[string]any{}
					}
					rawInput, err := json.Marshal(args)
					if err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, fmt.Errorf("gemini marshal function args: %w", err)
					}

					var meta domain.Metadata
					if encodedSig != "" {
						meta = domain.Metadata{providerMetaKey: {"thoughtSignature": encodedSig}}
					}
					if err := emit(stream.ToolInputStartChunk{
						ToolCallID:       callID,
						ToolName:         part.FunctionCall.Name,
						ProviderMetadata: meta,
					}); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
					if err := emit(stream.ToolInputAvailableChunk{
						ToolCallID:       callID,
						ToolName:         part.FunctionCall.Name,
						Input:            rawInput,
						ProviderMetadata: meta,
					}); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}

				case part.Text != "" || encodedSig != "":
					if err := closeReasoning(); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
					if !textOpen {
						textID = fmt.Sprintf("text_%d", textSeq)
						textSeq++
						textOpen = true
						if err := emit(stream.TextStartChunk{ID: textID}); err != nil {
							return core.StepResult{Finish: core.FinishError, Usage: usage}, err
						}
					}
					if encodedSig != "" {
						textSig = encodedSig
					}
					if part.Text != "" {
						if err := emit(stream.TextDeltaChunk{ID: textID, Delta: part.Text}); err != nil {
							return core.StepResult{Finish: core.FinishError, Usage: usage}, err
						}
					}
				}
			}
		}

		if gm := cand.GroundingMetadata; gm != nil {
			if len(gm.WebSearchQueries) > 0 && !searchToolEmitted {
				searchToolEmitted = true
				if err := closeReasoning(); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				if err := closeText(); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				inRaw, err := json.Marshal(map[string]any{"queries": gm.WebSearchQueries})
				if err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				var sourceItems []map[string]any
				for _, gc := range gm.GroundingChunks {
					if gc != nil && gc.Web != nil && gc.Web.URI != "" {
						sourceItems = append(sourceItems, map[string]any{
							"url":   gc.Web.URI,
							"title": gc.Web.Title,
						})
					}
				}
				outRaw, err := json.Marshal(map[string]any{"sources": sourceItems})
				if err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				const searchCallID = "google_search_0"
				if err := emit(stream.ToolInputAvailableChunk{
					ToolCallID:       searchCallID,
					ToolName:         "web_search",
					Input:            inRaw,
					ProviderExecuted: true,
				}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
				if err := emit(stream.ToolOutputAvailableChunk{
					ToolCallID:       searchCallID,
					Output:           outRaw,
					ProviderExecuted: true,
				}); err != nil {
					return core.StepResult{Finish: core.FinishError, Usage: usage}, err
				}
			}
			for _, gc := range gm.GroundingChunks {
				if gc != nil && gc.Web != nil && gc.Web.URI != "" {
					if err := emitSource(gc.Web.URI, gc.Web.Title); err != nil {
						return core.StepResult{Finish: core.FinishError, Usage: usage}, err
					}
				}
			}
		}

		if cand.FinishReason != "" && cand.FinishReason != genai.FinishReasonUnspecified {
			finish = mapFinishReason(cand.FinishReason)
		}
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

	if hasFunctionCalls {
		finish = core.FinishToolCalls
	}

	return core.StepResult{
		Finish: finish,
		Usage:  usage,
	}, nil
}

func mapFinishReason(reason genai.FinishReason) core.FinishReason {
	switch reason {
	case genai.FinishReasonStop:
		return core.FinishStop
	case genai.FinishReasonMaxTokens:
		return core.FinishLength
	case genai.FinishReasonSafety,
		genai.FinishReasonRecitation,
		genai.FinishReasonBlocklist,
		genai.FinishReasonProhibitedContent,
		genai.FinishReasonSPII:
		return core.FinishContentFilter
	default:
		return core.FinishOther
	}
}

func buildConfig(req core.StepRequest) *genai.GenerateContentConfig {
	cfg := &genai.GenerateContentConfig{
		AutomaticContinuation: genai.Ptr(false),
	}

	if strings.TrimSpace(req.System) != "" {
		cfg.SystemInstruction = genai.NewContentFromText(req.System, genai.RoleUser)
	}
	if req.Options.MaxTokens > 0 {
		cfg.MaxOutputTokens = int32(req.Options.MaxTokens)
	}
	if req.Options.Temperature != nil {
		temp := float32(*req.Options.Temperature)
		cfg.Temperature = &temp
	}
	if effort := strings.ToLower(strings.TrimSpace(req.Options.ReasoningEffort)); effort != "" && effort != "none" {
		budget, ok := thinkingBudgets[effort]
		if !ok {
			budget = thinkingBudgets["medium"]
		}
		cfg.ThinkingConfig = &genai.ThinkingConfig{
			IncludeThoughts: true,
			ThinkingBudget:  &budget,
		}
	}

	var tools []*genai.Tool
	if len(req.Tools) > 0 {
		decls := make([]*genai.FunctionDeclaration, 0, len(req.Tools))
		for _, spec := range req.Tools {
			decls = append(decls, &genai.FunctionDeclaration{
				Name:                 spec.Name,
				Description:          spec.Description,
				ParametersJsonSchema: core.ParseJSONObject(spec.InputSchema),
			})
		}
		tools = append(tools, &genai.Tool{FunctionDeclarations: decls})
	}
	if core.HasNativeTool(req.NativeTools, core.NativeWebSearch) {
		tools = append(tools, &genai.Tool{GoogleSearch: &genai.GoogleSearch{}})
	}
	if len(tools) > 0 {
		cfg.Tools = tools
	}

	return cfg
}

func buildContents(history []domain.Message, loader core.AttachmentLoader) ([]*genai.Content, error) {
	var contents []*genai.Content
	appendTurn := func(role string, parts []*genai.Part) {
		if len(parts) == 0 {
			return
		}
		if len(contents) > 0 && contents[len(contents)-1].Role == role {
			contents[len(contents)-1].Parts = append(contents[len(contents)-1].Parts, parts...)
			return
		}
		contents = append(contents, &genai.Content{
			Role:  role,
			Parts: parts,
		})
	}

	for _, msg := range history {
		switch msg.Role {
		case domain.RoleUser:
			parts, err := buildUserParts(msg.Parts, loader)
			if err != nil {
				return nil, err
			}
			appendTurn(genai.RoleUser, parts)

		case domain.RoleAssistant:
			var modelParts []*genai.Part
			var responseParts []*genai.Part

			flushStep := func() {
				if len(modelParts) > 0 {
					appendTurn(genai.RoleModel, modelParts)
					modelParts = nil
				}
				if len(responseParts) > 0 {
					appendTurn(genai.RoleUser, responseParts)
					responseParts = nil
				}
			}

			for _, p := range msg.Parts {
				switch v := p.(type) {
				case domain.StepStartPart:
					flushStep()

				case domain.ReasoningPart:
					sigBytes := decodeThoughtSignature(v.ProviderMetadata)
					if len(sigBytes) > 0 {
						modelParts = append(modelParts, &genai.Part{
							Text:             v.Text,
							Thought:          true,
							ThoughtSignature: sigBytes,
						})
					}

				case domain.TextPart:
					if v.Text != "" {
						modelParts = append(modelParts, &genai.Part{
							Text:             v.Text,
							ThoughtSignature: decodeThoughtSignature(v.ProviderMetadata),
						})
					}

				case domain.ArtifactPart:
					modelParts = append(modelParts, genai.NewPartFromText(core.FormatArtifactReference(v)))

				case domain.ToolPart:
					if v.ProviderExecuted || v.State == domain.ToolInputStreaming {
						continue
					}
					modelParts = append(modelParts, &genai.Part{
						FunctionCall: &genai.FunctionCall{
							ID:   v.ToolCallID,
							Name: v.ToolName,
							Args: core.ParseJSONObject(v.Input),
						},
						ThoughtSignature: decodeThoughtSignature(v.CallProviderMetadata),
					})
					if v.State == domain.ToolOutputAvailable || v.State == domain.ToolOutputError || v.State == domain.ToolOutputDenied {
						responseParts = append(responseParts, &genai.Part{
							FunctionResponse: &genai.FunctionResponse{
								ID:       v.ToolCallID,
								Name:     v.ToolName,
								Response: buildFunctionResponseObject(v),
							},
						})
					}
				}
			}
			flushStep()
		}
	}

	return contents, nil
}

func buildUserParts(parts []domain.Part, loader core.AttachmentLoader) ([]*genai.Part, error) {
	var out []*genai.Part
	for _, p := range parts {
		switch v := p.(type) {
		case domain.TextPart:
			if v.Text != "" {
				out = append(out, genai.NewPartFromText(v.Text))
			}

		case domain.ArtifactPart:
			out = append(out, genai.NewPartFromText(core.FormatArtifactReference(v)))

		case domain.FilePart:
			mediaType, data, err := core.LoadFileData(loader, v)
			if err != nil {
				return nil, err
			}
			if !core.IsImageMediaType(mediaType) && !core.IsPDFMediaType(mediaType) {
				return nil, fmt.Errorf("gemini: unsupported attachment media type %q", mediaType)
			}
			out = append(out, genai.NewPartFromBytes(data, mediaType))
		}
	}
	return out, nil
}

func buildFunctionResponseObject(tp domain.ToolPart) map[string]any {
	if tp.State == domain.ToolOutputAvailable && len(tp.Output) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(tp.Output, &obj); err == nil && obj != nil {
			return obj
		}
		var val any
		if err := json.Unmarshal(tp.Output, &val); err == nil {
			return map[string]any{"result": val}
		}
	}
	text, isErr := core.FormatToolResultText(tp)
	if isErr {
		return map[string]any{"error": text}
	}
	return map[string]any{"result": text}
}

func decodeThoughtSignature(meta domain.Metadata) []byte {
	encoded, ok := core.ProviderMetaString(meta, providerMetaKey, "thoughtSignature")
	if !ok {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	return decoded
}
