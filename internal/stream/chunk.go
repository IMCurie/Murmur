package stream

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

type Chunk interface {
	isChunk()
	ChunkType() string
}

type StartChunk struct {
	MessageID       string          `json:"messageId,omitempty"`
	MessageMetadata json.RawMessage `json:"messageMetadata,omitempty"`
}

func (StartChunk) isChunk()          {}
func (StartChunk) ChunkType() string { return "start" }

type StartStepChunk struct{}

func (StartStepChunk) isChunk()          {}
func (StartStepChunk) ChunkType() string { return "start-step" }

type FinishStepChunk struct{}

func (FinishStepChunk) isChunk()          {}
func (FinishStepChunk) ChunkType() string { return "finish-step" }

type FinishChunk struct {
	FinishReason    string          `json:"finishReason,omitempty"`
	MessageMetadata json.RawMessage `json:"messageMetadata,omitempty"`
}

func (FinishChunk) isChunk()          {}
func (FinishChunk) ChunkType() string { return "finish" }

type AbortChunk struct {
	Reason string `json:"reason,omitempty"`
}

func (AbortChunk) isChunk()          {}
func (AbortChunk) ChunkType() string { return "abort" }

type ErrorChunk struct {
	ErrorText string `json:"errorText"`
}

func (ErrorChunk) isChunk()          {}
func (ErrorChunk) ChunkType() string { return "error" }

type TextStartChunk struct {
	ID               string          `json:"id"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (TextStartChunk) isChunk()          {}
func (TextStartChunk) ChunkType() string { return "text-start" }

type TextDeltaChunk struct {
	ID               string          `json:"id"`
	Delta            string          `json:"delta"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (TextDeltaChunk) isChunk()          {}
func (TextDeltaChunk) ChunkType() string { return "text-delta" }

type TextEndChunk struct {
	ID               string          `json:"id"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (TextEndChunk) isChunk()          {}
func (TextEndChunk) ChunkType() string { return "text-end" }

type ReasoningStartChunk struct {
	ID               string          `json:"id"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (ReasoningStartChunk) isChunk()          {}
func (ReasoningStartChunk) ChunkType() string { return "reasoning-start" }

type ReasoningDeltaChunk struct {
	ID               string          `json:"id"`
	Delta            string          `json:"delta"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (ReasoningDeltaChunk) isChunk()          {}
func (ReasoningDeltaChunk) ChunkType() string { return "reasoning-delta" }

type ReasoningEndChunk struct {
	ID               string          `json:"id"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (ReasoningEndChunk) isChunk()          {}
func (ReasoningEndChunk) ChunkType() string { return "reasoning-end" }

type SourceURLChunk struct {
	SourceID         string          `json:"sourceId"`
	URL              string          `json:"url"`
	Title            string          `json:"title,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (SourceURLChunk) isChunk()          {}
func (SourceURLChunk) ChunkType() string { return "source-url" }

type FileChunk struct {
	URL              string          `json:"url"`
	MediaType        string          `json:"mediaType"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (FileChunk) isChunk()          {}
func (FileChunk) ChunkType() string { return "file" }

type ToolInputStartChunk struct {
	ToolCallID       string          `json:"toolCallId"`
	ToolName         string          `json:"toolName"`
	InputEncoding    string          `json:"inputEncoding,omitempty"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
	Dynamic          bool            `json:"dynamic,omitempty"`
	Title            string          `json:"title,omitempty"`
}

func (ToolInputStartChunk) isChunk()          {}
func (ToolInputStartChunk) ChunkType() string { return "tool-input-start" }

type ToolInputDeltaChunk struct {
	ToolCallID     string `json:"toolCallId"`
	InputTextDelta string `json:"inputTextDelta"`
}

func (ToolInputDeltaChunk) isChunk()          {}
func (ToolInputDeltaChunk) ChunkType() string { return "tool-input-delta" }

type ToolInputAvailableChunk struct {
	ToolCallID       string          `json:"toolCallId"`
	ToolName         string          `json:"toolName"`
	Input            json.RawMessage `json:"input"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
	Dynamic          bool            `json:"dynamic,omitempty"`
	Title            string          `json:"title,omitempty"`
}

func (ToolInputAvailableChunk) isChunk()          {}
func (ToolInputAvailableChunk) ChunkType() string { return "tool-input-available" }

type ToolInputErrorChunk struct {
	ToolCallID       string          `json:"toolCallId"`
	ToolName         string          `json:"toolName"`
	Input            json.RawMessage `json:"input,omitempty"`
	ErrorText        string          `json:"errorText"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
	Dynamic          bool            `json:"dynamic,omitempty"`
	Title            string          `json:"title,omitempty"`
}

func (ToolInputErrorChunk) isChunk()          {}
func (ToolInputErrorChunk) ChunkType() string { return "tool-input-error" }

type ToolApprovalRequestChunk struct {
	ApprovalID string `json:"approvalId"`
	ToolCallID string `json:"toolCallId"`
	Reason     string `json:"reason,omitempty"`
}

func (ToolApprovalRequestChunk) isChunk()          {}
func (ToolApprovalRequestChunk) ChunkType() string { return "tool-approval-request" }

type ToolApprovalResponseChunk struct {
	ApprovalID       string          `json:"approvalId"`
	Approved         bool            `json:"approved"`
	Reason           string          `json:"reason,omitempty"`
	ProviderExecuted *bool           `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
}

func (ToolApprovalResponseChunk) isChunk()          {}
func (ToolApprovalResponseChunk) ChunkType() string { return "tool-approval-response" }

type ToolOutputAvailableChunk struct {
	ToolCallID       string          `json:"toolCallId"`
	Output           json.RawMessage `json:"output"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
	Dynamic          bool            `json:"dynamic,omitempty"`
	Preliminary      bool            `json:"preliminary,omitempty"`
}

func (ToolOutputAvailableChunk) isChunk()          {}
func (ToolOutputAvailableChunk) ChunkType() string { return "tool-output-available" }

type ToolOutputErrorChunk struct {
	ToolCallID       string          `json:"toolCallId"`
	ErrorText        string          `json:"errorText"`
	ProviderExecuted bool            `json:"providerExecuted,omitempty"`
	ProviderMetadata domain.Metadata `json:"providerMetadata,omitempty"`
	Dynamic          bool            `json:"dynamic,omitempty"`
}

func (ToolOutputErrorChunk) isChunk()          {}
func (ToolOutputErrorChunk) ChunkType() string { return "tool-output-error" }

type ToolOutputDeniedChunk struct {
	ToolCallID string `json:"toolCallId"`
}

func (ToolOutputDeniedChunk) isChunk()          {}
func (ToolOutputDeniedChunk) ChunkType() string { return "tool-output-denied" }

type ArtifactData struct {
	ArtifactID domain.ArtifactID   `json:"artifactId"`
	Version    int                 `json:"version"`
	Title      string              `json:"title"`
	Kind       domain.ArtifactKind `json:"kind"`
}

type DataArtifactChunk struct {
	ID        string       `json:"id,omitempty"`
	Data      ArtifactData `json:"data"`
	Transient bool         `json:"transient,omitempty"`
}

func (DataArtifactChunk) isChunk()          {}
func (DataArtifactChunk) ChunkType() string { return "data-artifact" }

// ThoughtData is what the app adds to the Index-th reasoning part of a
// message: how long it took, and short lines that say what it was about.
type ThoughtData struct {
	Index      int      `json:"index"`
	DurationMs int64    `json:"durationMs,omitempty"`
	Lines      []string `json:"lines,omitempty"`
	// Starts[i] is where the reasoning that Lines[i] sums up begins, in
	// characters (Unicode code points); it runs to the next line's start.
	Starts []int `json:"starts,omitempty"`
}

// DataThoughtChunk carries ThoughtData; a later one with the same ID replaces it.
type DataThoughtChunk struct {
	ID   string      `json:"id"`
	Data ThoughtData `json:"data"`
}

func (DataThoughtChunk) isChunk()          {}
func (DataThoughtChunk) ChunkType() string { return "data-thought" }

func MarshalChunk(c Chunk) ([]byte, error) {
	if c == nil {
		return nil, errors.New("stream: nil chunk")
	}
	switch v := c.(type) {
	case StartChunk:
		return marshalTyped(v.ChunkType(), v)
	case StartStepChunk:
		return json.Marshal(struct {
			Type string `json:"type"`
		}{Type: v.ChunkType()})
	case FinishStepChunk:
		return json.Marshal(struct {
			Type string `json:"type"`
		}{Type: v.ChunkType()})
	case FinishChunk:
		return marshalTyped(v.ChunkType(), v)
	case AbortChunk:
		return marshalTyped(v.ChunkType(), v)
	case ErrorChunk:
		return marshalTyped(v.ChunkType(), v)
	case TextStartChunk:
		return marshalTyped(v.ChunkType(), v)
	case TextDeltaChunk:
		return marshalTyped(v.ChunkType(), v)
	case TextEndChunk:
		return marshalTyped(v.ChunkType(), v)
	case ReasoningStartChunk:
		return marshalTyped(v.ChunkType(), v)
	case ReasoningDeltaChunk:
		return marshalTyped(v.ChunkType(), v)
	case ReasoningEndChunk:
		return marshalTyped(v.ChunkType(), v)
	case SourceURLChunk:
		return marshalTyped(v.ChunkType(), v)
	case FileChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolInputStartChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolInputDeltaChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolInputAvailableChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolInputErrorChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolApprovalRequestChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolApprovalResponseChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolOutputAvailableChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolOutputErrorChunk:
		return marshalTyped(v.ChunkType(), v)
	case ToolOutputDeniedChunk:
		return marshalTyped(v.ChunkType(), v)
	case DataArtifactChunk:
		return marshalTyped(v.ChunkType(), v)
	case DataThoughtChunk:
		return marshalTyped(v.ChunkType(), v)
	default:
		return nil, fmt.Errorf("stream: unsupported chunk %T", c)
	}
}

func marshalTyped[T any](chunkType string, v T) ([]byte, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' {
		return nil, fmt.Errorf("stream: expected JSON object for %s", chunkType)
	}
	typeJSON, err := json.Marshal(chunkType)
	if err != nil {
		return nil, err
	}
	inner := bytes.TrimSpace(trimmed[1 : len(trimmed)-1])
	var buf bytes.Buffer
	buf.WriteString(`{"type":`)
	buf.Write(typeJSON)
	if len(inner) > 0 {
		buf.WriteByte(',')
		buf.Write(inner)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func UnmarshalChunk(data []byte) (Chunk, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("stream: decode chunk header: %w", err)
	}
	switch head.Type {
	case "start":
		return unmarshalAs[StartChunk](data)
	case "start-step":
		return StartStepChunk{}, nil
	case "finish-step":
		return FinishStepChunk{}, nil
	case "finish":
		return unmarshalAs[FinishChunk](data)
	case "abort":
		return unmarshalAs[AbortChunk](data)
	case "error":
		return unmarshalAs[ErrorChunk](data)
	case "text-start":
		return unmarshalAs[TextStartChunk](data)
	case "text-delta":
		return unmarshalAs[TextDeltaChunk](data)
	case "text-end":
		return unmarshalAs[TextEndChunk](data)
	case "reasoning-start":
		return unmarshalAs[ReasoningStartChunk](data)
	case "reasoning-delta":
		return unmarshalAs[ReasoningDeltaChunk](data)
	case "reasoning-end":
		return unmarshalAs[ReasoningEndChunk](data)
	case "source-url":
		return unmarshalAs[SourceURLChunk](data)
	case "file":
		return unmarshalAs[FileChunk](data)
	case "tool-input-start":
		return unmarshalAs[ToolInputStartChunk](data)
	case "tool-input-delta":
		return unmarshalAs[ToolInputDeltaChunk](data)
	case "tool-input-available":
		return unmarshalAs[ToolInputAvailableChunk](data)
	case "tool-input-error":
		return unmarshalAs[ToolInputErrorChunk](data)
	case "tool-approval-request":
		return unmarshalAs[ToolApprovalRequestChunk](data)
	case "tool-approval-response":
		return unmarshalAs[ToolApprovalResponseChunk](data)
	case "tool-output-available":
		return unmarshalAs[ToolOutputAvailableChunk](data)
	case "tool-output-error":
		return unmarshalAs[ToolOutputErrorChunk](data)
	case "tool-output-denied":
		return unmarshalAs[ToolOutputDeniedChunk](data)
	case "data-artifact":
		return unmarshalAs[DataArtifactChunk](data)
	case "data-thought":
		return unmarshalAs[DataThoughtChunk](data)
	default:
		return nil, fmt.Errorf("stream: unknown chunk type %q", head.Type)
	}
}

func unmarshalAs[T Chunk](data []byte) (Chunk, error) {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return v, nil
}
