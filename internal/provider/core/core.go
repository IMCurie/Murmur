package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

type Adapter interface {
	Step(ctx context.Context, req StepRequest, emit func(stream.Chunk) error) (StepResult, error)
	Validate(ctx context.Context) error
	ListModels(ctx context.Context) ([]domain.ModelInfo, error)
}

type Factory func(cfg domain.ProviderConfig, apiKey string) (Adapter, error)

type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

type NativeToolKind string

const (
	NativeWebSearch NativeToolKind = "web_search"
)

type NativeTool struct {
	Kind NativeToolKind `json:"kind"`
}

type ModelOptions struct {
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	MaxTokens       int      `json:"maxTokens,omitempty"`
}

type AttachmentLoader func(url string) (mediaType string, data []byte, err error)

type StepRequest struct {
	Model          string
	System         string
	History        []domain.Message
	Tools          []ToolSpec
	NativeTools    []NativeTool
	Options        ModelOptions
	LoadAttachment AttachmentLoader
}

type FinishReason string

const (
	FinishStop          FinishReason = "stop"
	FinishToolCalls     FinishReason = "tool-calls"
	FinishLength        FinishReason = "length"
	FinishContentFilter FinishReason = "content-filter"
	FinishError         FinishReason = "error"
	FinishOther         FinishReason = "other"
)

type StepResult struct {
	Finish FinishReason
	Usage  domain.Usage
}

var defaultBaseURLs = map[domain.ProviderKind]string{
	domain.ProviderDeepSeek:   "https://api.deepseek.com/v1",
	domain.ProviderOpenRouter: "https://openrouter.ai/api/v1",
	domain.ProviderOllama:     "http://localhost:11434/v1",
}

func DefaultBaseURL(kind domain.ProviderKind) string {
	return defaultBaseURLs[kind]
}

func ResolveBaseURL(cfg domain.ProviderConfig) string {
	if trimmed := strings.TrimSpace(cfg.BaseURL); trimmed != "" {
		return trimmed
	}
	return DefaultBaseURL(cfg.Kind)
}

func FormatArtifactReference(p domain.ArtifactPart) string {
	return fmt.Sprintf("Artifact %s (%s, version %d)", p.Title, p.ArtifactID, p.Version)
}

func HasNativeTool(tools []NativeTool, kind NativeToolKind) bool {
	for _, t := range tools {
		if t.Kind == kind {
			return true
		}
	}
	return false
}

func LoadFileData(loader AttachmentLoader, part domain.FilePart) (string, []byte, error) {
	if strings.HasPrefix(part.URL, "data:") {
		mediaType, data, err := decodeDataURL(part.URL)
		if err != nil {
			return "", nil, err
		}
		if mediaType == "" {
			mediaType = part.MediaType
		}
		return mediaType, data, nil
	}
	if loader == nil {
		return "", nil, fmt.Errorf("provider: attachment loader is required for %q", part.URL)
	}
	mediaType, data, err := loader(part.URL)
	if err != nil {
		return "", nil, fmt.Errorf("provider: load attachment %q: %w", part.URL, err)
	}
	if mediaType == "" {
		mediaType = part.MediaType
	}
	return mediaType, data, nil
}

func decodeDataURL(raw string) (string, []byte, error) {
	rest, ok := strings.CutPrefix(raw, "data:")
	if !ok {
		return "", nil, fmt.Errorf("provider: invalid data URL")
	}
	header, payload, ok := strings.Cut(rest, ",")
	if !ok {
		return "", nil, fmt.Errorf("provider: malformed data URL")
	}
	isBase64 := strings.HasSuffix(header, ";base64")
	mediaType := strings.TrimSuffix(header, ";base64")
	if idx := strings.IndexByte(mediaType, ';'); idx >= 0 {
		mediaType = mediaType[:idx]
	}
	if isBase64 {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return "", nil, fmt.Errorf("provider: decode base64 data URL: %w", err)
		}
		return mediaType, decoded, nil
	}
	unescaped, err := url.QueryUnescape(payload)
	if err != nil {
		return "", nil, fmt.Errorf("provider: unescape data URL: %w", err)
	}
	return mediaType, []byte(unescaped), nil
}

func IsImageMediaType(mediaType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mediaType)), "image/")
}

func IsPDFMediaType(mediaType string) bool {
	return strings.EqualFold(strings.TrimSpace(mediaType), "application/pdf")
}

func ParseJSONObject(raw json.RawMessage) map[string]any {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(trimmed, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func ParseJSONValue(raw string) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace([]byte(raw))
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(trimmed) {
		return nil, errors.New("invalid JSON")
	}
	return bytes.Clone(trimmed), nil
}

func FormatToolResultText(tp domain.ToolPart) (text string, isError bool) {
	switch tp.State {
	case domain.ToolOutputAvailable:
		trimmed := bytes.TrimSpace(tp.Output)
		if len(trimmed) == 0 {
			return "{}", false
		}
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil {
			return s, false
		}
		return string(trimmed), false
	case domain.ToolOutputError:
		if tp.ErrorText != "" {
			return tp.ErrorText, true
		}
		return "tool execution failed", true
	case domain.ToolOutputDenied:
		if tp.Approval != nil && tp.Approval.Reason != "" {
			return "tool execution denied: " + tp.Approval.Reason, true
		}
		return "tool execution denied by user", true
	default:
		return "", false
	}
}

func ProviderMetaString(meta domain.Metadata, providerKey, field string) (string, bool) {
	if meta == nil {
		return "", false
	}
	ns, ok := meta[providerKey]
	if !ok || ns == nil {
		return "", false
	}
	raw, ok := ns[field]
	if !ok {
		return "", false
	}
	s, ok := raw.(string)
	if !ok || s == "" {
		return "", false
	}
	return s, true
}

func ValidateBaseURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("provider: invalid base URL %q", raw)
	}
	return nil
}
