package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Part interface {
	isPart()
}

type PartState string

const (
	PartStateStreaming PartState = "streaming"
	PartStateDone      PartState = "done"
)

type TextPart struct {
	Text             string    `json:"text"`
	State            PartState `json:"state,omitempty"`
	ProviderMetadata Metadata  `json:"providerMetadata,omitempty"`
}

func (TextPart) isPart() {}

type ReasoningPart struct {
	ID               string    `json:"id,omitempty"`
	Text             string    `json:"text"`
	State            PartState `json:"state,omitempty"`
	ProviderMetadata Metadata  `json:"providerMetadata,omitempty"`
}

func (ReasoningPart) isPart() {}

type FilePart struct {
	MediaType        string   `json:"mediaType"`
	Filename         string   `json:"filename,omitempty"`
	URL              string   `json:"url"`
	ProviderMetadata Metadata `json:"providerMetadata,omitempty"`
}

func (FilePart) isPart() {}

type SourceURLPart struct {
	SourceID         string   `json:"sourceId"`
	URL              string   `json:"url"`
	Title            string   `json:"title,omitempty"`
	ProviderMetadata Metadata `json:"providerMetadata,omitempty"`
}

func (SourceURLPart) isPart() {}

type StepStartPart struct{}

func (StepStartPart) isPart() {}

type ToolState string

const (
	ToolInputStreaming    ToolState = "input-streaming"
	ToolInputAvailable    ToolState = "input-available"
	ToolApprovalRequested ToolState = "approval-requested"
	ToolApprovalResponded ToolState = "approval-responded"
	ToolOutputAvailable   ToolState = "output-available"
	ToolOutputError       ToolState = "output-error"
	ToolOutputDenied      ToolState = "output-denied"
)

func (s ToolState) Valid() bool {
	switch s {
	case ToolInputStreaming,
		ToolInputAvailable,
		ToolApprovalRequested,
		ToolApprovalResponded,
		ToolOutputAvailable,
		ToolOutputError,
		ToolOutputDenied:
		return true
	default:
		return false
	}
}

type Approval struct {
	ID            string `json:"id"`
	Approved      *bool  `json:"approved,omitempty"`
	Reason        string `json:"reason,omitempty"`
	RequestReason string `json:"requestReason,omitempty"`
}

type ToolPart struct {
	ToolName               string          `json:"-"`
	ToolCallID             string          `json:"toolCallId"`
	State                  ToolState       `json:"state"`
	Title                  string          `json:"title,omitempty"`
	Input                  json.RawMessage `json:"input,omitempty"`
	RawInput               string          `json:"rawInput,omitempty"`
	Output                 json.RawMessage `json:"output,omitempty"`
	ErrorText              string          `json:"errorText,omitempty"`
	Approval               *Approval       `json:"approval,omitempty"`
	ProviderExecuted       bool            `json:"providerExecuted,omitempty"`
	Preliminary            bool            `json:"preliminary,omitempty"`
	Dynamic                bool            `json:"-"`
	CallProviderMetadata   Metadata        `json:"callProviderMetadata,omitempty"`
	ResultProviderMetadata Metadata        `json:"resultProviderMetadata,omitempty"`
}

func (ToolPart) isPart() {}

type ArtifactPart struct {
	ID         string       `json:"-"`
	ArtifactID ArtifactID   `json:"artifactId"`
	Version    int          `json:"version"`
	Title      string       `json:"title"`
	Kind       ArtifactKind `json:"kind"`
}

func (ArtifactPart) isPart() {}

// ThoughtPart is what the app knows about the Index-th reasoning part of its
// message: how long it took and short lines that say what it was about. It is
// for display only and never sent back to a model.
type ThoughtPart struct {
	ID         string   `json:"-"`
	Index      int      `json:"index"`
	DurationMs int64    `json:"durationMs,omitempty"`
	Lines      []string `json:"lines,omitempty"`
	// Starts[i] is where the reasoning Lines[i] sums up begins, in code points.
	Starts []int `json:"starts,omitempty"`
}

func (ThoughtPart) isPart() {}

type UnknownPart struct {
	Raw json.RawMessage
}

func (UnknownPart) isPart() {}

type wireTextPart struct {
	Type             string    `json:"type"`
	Text             string    `json:"text"`
	State            PartState `json:"state,omitempty"`
	ProviderMetadata Metadata  `json:"providerMetadata,omitempty"`
}

type wireReasoningPart struct {
	Type             string    `json:"type"`
	ID               string    `json:"id,omitempty"`
	Text             string    `json:"text"`
	State            PartState `json:"state,omitempty"`
	ProviderMetadata Metadata  `json:"providerMetadata,omitempty"`
}

type wireFilePart struct {
	Type             string   `json:"type"`
	MediaType        string   `json:"mediaType"`
	Filename         string   `json:"filename,omitempty"`
	URL              string   `json:"url"`
	ProviderMetadata Metadata `json:"providerMetadata,omitempty"`
}

type wireSourceURLPart struct {
	Type             string   `json:"type"`
	SourceID         string   `json:"sourceId"`
	URL              string   `json:"url"`
	Title            string   `json:"title,omitempty"`
	ProviderMetadata Metadata `json:"providerMetadata,omitempty"`
}

type wireStepStartPart struct {
	Type string `json:"type"`
}

type wireToolPart struct {
	Type                   string          `json:"type"`
	ToolName               string          `json:"toolName,omitempty"`
	ToolCallID             string          `json:"toolCallId"`
	State                  ToolState       `json:"state"`
	Title                  string          `json:"title,omitempty"`
	Input                  json.RawMessage `json:"input,omitempty"`
	RawInput               string          `json:"rawInput,omitempty"`
	Output                 json.RawMessage `json:"output,omitempty"`
	ErrorText              string          `json:"errorText,omitempty"`
	Approval               *Approval       `json:"approval,omitempty"`
	ProviderExecuted       bool            `json:"providerExecuted,omitempty"`
	Preliminary            bool            `json:"preliminary,omitempty"`
	CallProviderMetadata   Metadata        `json:"callProviderMetadata,omitempty"`
	ResultProviderMetadata Metadata        `json:"resultProviderMetadata,omitempty"`
}

type wireArtifactData struct {
	ArtifactID ArtifactID   `json:"artifactId"`
	Version    int          `json:"version"`
	Title      string       `json:"title"`
	Kind       ArtifactKind `json:"kind"`
}

type wireThoughtData struct {
	Index      int      `json:"index"`
	DurationMs int64    `json:"durationMs,omitempty"`
	Lines      []string `json:"lines,omitempty"`
	Starts     []int    `json:"starts,omitempty"`
}

type wireThoughtPart struct {
	Type string          `json:"type"`
	ID   string          `json:"id,omitempty"`
	Data wireThoughtData `json:"data"`
}

type wireArtifactPart struct {
	Type string           `json:"type"`
	ID   string           `json:"id,omitempty"`
	Data wireArtifactData `json:"data"`
}

func MarshalPart(p Part) ([]byte, error) {
	switch v := p.(type) {
	case TextPart:
		return json.Marshal(wireTextPart{
			Type:             "text",
			Text:             v.Text,
			State:            v.State,
			ProviderMetadata: v.ProviderMetadata,
		})
	case ReasoningPart:
		return json.Marshal(wireReasoningPart{
			Type:             "reasoning",
			ID:               v.ID,
			Text:             v.Text,
			State:            v.State,
			ProviderMetadata: v.ProviderMetadata,
		})
	case FilePart:
		return json.Marshal(wireFilePart{
			Type:             "file",
			MediaType:        v.MediaType,
			Filename:         v.Filename,
			URL:              v.URL,
			ProviderMetadata: v.ProviderMetadata,
		})
	case SourceURLPart:
		return json.Marshal(wireSourceURLPart{
			Type:             "source-url",
			SourceID:         v.SourceID,
			URL:              v.URL,
			Title:            v.Title,
			ProviderMetadata: v.ProviderMetadata,
		})
	case StepStartPart:
		return json.Marshal(wireStepStartPart{Type: "step-start"})
	case ToolPart:
		w := wireToolPart{
			ToolCallID:             v.ToolCallID,
			State:                  v.State,
			Title:                  v.Title,
			Input:                  v.Input,
			RawInput:               v.RawInput,
			Output:                 v.Output,
			ErrorText:              v.ErrorText,
			Approval:               v.Approval,
			ProviderExecuted:       v.ProviderExecuted,
			Preliminary:            v.Preliminary,
			CallProviderMetadata:   v.CallProviderMetadata,
			ResultProviderMetadata: v.ResultProviderMetadata,
		}
		if v.Dynamic {
			w.Type = "dynamic-tool"
			w.ToolName = v.ToolName
		} else {
			if v.ToolName == "" {
				return nil, errors.New("domain: tool part missing tool name")
			}
			w.Type = "tool-" + v.ToolName
		}
		return json.Marshal(w)
	case ThoughtPart:
		return json.Marshal(wireThoughtPart{
			Type: "data-thought",
			ID:   v.ID,
			Data: wireThoughtData{Index: v.Index, DurationMs: v.DurationMs, Lines: v.Lines, Starts: v.Starts},
		})
	case ArtifactPart:
		return json.Marshal(wireArtifactPart{
			Type: "data-artifact",
			ID:   v.ID,
			Data: wireArtifactData{
				ArtifactID: v.ArtifactID,
				Version:    v.Version,
				Title:      v.Title,
				Kind:       v.Kind,
			},
		})
	case UnknownPart:
		if len(bytes.TrimSpace(v.Raw)) == 0 {
			return nil, errors.New("domain: empty unknown part")
		}
		return bytes.Clone(v.Raw), nil
	default:
		return nil, fmt.Errorf("domain: unsupported part %T", p)
	}
}

func UnmarshalPart(data []byte) (Part, error) {
	var header struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, fmt.Errorf("domain: decode part header: %w", err)
	}
	if header.Type == "" {
		return nil, errors.New("domain: part missing type")
	}

	switch header.Type {
	case "text":
		var w wireTextPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return TextPart{
			Text:             w.Text,
			State:            w.State,
			ProviderMetadata: w.ProviderMetadata,
		}, nil
	case "reasoning":
		var w wireReasoningPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return ReasoningPart{
			ID:               w.ID,
			Text:             w.Text,
			State:            w.State,
			ProviderMetadata: w.ProviderMetadata,
		}, nil
	case "file":
		var w wireFilePart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return FilePart{
			MediaType:        w.MediaType,
			Filename:         w.Filename,
			URL:              w.URL,
			ProviderMetadata: w.ProviderMetadata,
		}, nil
	case "source-url":
		var w wireSourceURLPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return SourceURLPart{
			SourceID:         w.SourceID,
			URL:              w.URL,
			Title:            w.Title,
			ProviderMetadata: w.ProviderMetadata,
		}, nil
	case "step-start":
		return StepStartPart{}, nil
	case "data-thought":
		var w wireThoughtPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return ThoughtPart{ID: w.ID, Index: w.Data.Index, DurationMs: w.Data.DurationMs, Lines: w.Data.Lines, Starts: w.Data.Starts}, nil
	case "data-artifact":
		var w wireArtifactPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		return ArtifactPart{
			ID:         w.ID,
			ArtifactID: w.Data.ArtifactID,
			Version:    w.Data.Version,
			Title:      w.Data.Title,
			Kind:       w.Data.Kind,
		}, nil
	case "dynamic-tool":
		var w wireToolPart
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, err
		}
		if w.ToolName == "" {
			return nil, errors.New("domain: dynamic-tool part missing toolName")
		}
		return ToolPart{
			ToolName:               w.ToolName,
			ToolCallID:             w.ToolCallID,
			State:                  w.State,
			Title:                  w.Title,
			Input:                  w.Input,
			RawInput:               w.RawInput,
			Output:                 w.Output,
			ErrorText:              w.ErrorText,
			Approval:               w.Approval,
			ProviderExecuted:       w.ProviderExecuted,
			Preliminary:            w.Preliminary,
			Dynamic:                true,
			CallProviderMetadata:   w.CallProviderMetadata,
			ResultProviderMetadata: w.ResultProviderMetadata,
		}, nil
	default:
		if toolName, ok := strings.CutPrefix(header.Type, "tool-"); ok && toolName != "" {
			var w wireToolPart
			if err := json.Unmarshal(data, &w); err != nil {
				return nil, err
			}
			return ToolPart{
				ToolName:               toolName,
				ToolCallID:             w.ToolCallID,
				State:                  w.State,
				Title:                  w.Title,
				Input:                  w.Input,
				RawInput:               w.RawInput,
				Output:                 w.Output,
				ErrorText:              w.ErrorText,
				Approval:               w.Approval,
				ProviderExecuted:       w.ProviderExecuted,
				Preliminary:            w.Preliminary,
				Dynamic:                false,
				CallProviderMetadata:   w.CallProviderMetadata,
				ResultProviderMetadata: w.ResultProviderMetadata,
			}, nil
		}
		return UnknownPart{Raw: bytes.Clone(data)}, nil
	}
}

func MarshalParts(parts []Part) ([]byte, error) {
	raws := make([]json.RawMessage, len(parts))
	for i, p := range parts {
		b, err := MarshalPart(p)
		if err != nil {
			return nil, fmt.Errorf("parts[%d]: %w", i, err)
		}
		raws[i] = b
	}
	return json.Marshal(raws)
}

func UnmarshalParts(data []byte) ([]Part, error) {
	if len(bytes.TrimSpace(data)) == 0 || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil, nil
	}
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		return nil, err
	}
	parts := make([]Part, len(raws))
	for i, r := range raws {
		p, err := UnmarshalPart(r)
		if err != nil {
			return nil, fmt.Errorf("parts[%d]: %w", i, err)
		}
		parts[i] = p
	}
	return parts, nil
}

func ClonePart(p Part) Part {
	switch v := p.(type) {
	case TextPart:
		v.ProviderMetadata = CloneMetadata(v.ProviderMetadata)
		return v
	case ReasoningPart:
		v.ProviderMetadata = CloneMetadata(v.ProviderMetadata)
		return v
	case FilePart:
		v.ProviderMetadata = CloneMetadata(v.ProviderMetadata)
		return v
	case SourceURLPart:
		v.ProviderMetadata = CloneMetadata(v.ProviderMetadata)
		return v
	case StepStartPart:
		return v
	case ToolPart:
		v.Input = bytes.Clone(v.Input)
		v.Output = bytes.Clone(v.Output)
		v.CallProviderMetadata = CloneMetadata(v.CallProviderMetadata)
		v.ResultProviderMetadata = CloneMetadata(v.ResultProviderMetadata)
		if v.Approval != nil {
			cp := *v.Approval
			if cp.Approved != nil {
				b := *cp.Approved
				cp.Approved = &b
			}
			v.Approval = &cp
		}
		return v
	case ArtifactPart:
		return v
	case ThoughtPart:
		v.Lines = slices.Clone(v.Lines)
		v.Starts = slices.Clone(v.Starts)
		return v
	case UnknownPart:
		return UnknownPart{Raw: bytes.Clone(v.Raw)}
	default:
		return p
	}
}
