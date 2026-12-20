package stream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

type partialToolCall struct {
	text          string
	inputEncoding string
	toolName      string
	dynamic       bool
	title         string
}

type Assembler struct {
	parts           []domain.Part
	activeText      map[string]int
	activeReasoning map[string]int
	partialTools    map[string]*partialToolCall
}

func NewAssembler(initial []domain.Part) *Assembler {
	parts := make([]domain.Part, len(initial))
	for i, p := range initial {
		parts[i] = domain.ClonePart(p)
	}
	return &Assembler{
		parts:           parts,
		activeText:      make(map[string]int),
		activeReasoning: make(map[string]int),
		partialTools:    make(map[string]*partialToolCall),
	}
}

func (a *Assembler) Parts() []domain.Part {
	out := make([]domain.Part, len(a.parts))
	for i, p := range a.parts {
		out[i] = domain.ClonePart(p)
	}
	return out
}

func (a *Assembler) Apply(c Chunk) error {
	if c == nil {
		return fmt.Errorf("stream: nil chunk")
	}
	switch v := c.(type) {
	case StartChunk, FinishStepChunk, FinishChunk, AbortChunk, ErrorChunk:
		return nil

	case StartStepChunk:
		a.parts = append(a.parts, domain.StepStartPart{})
		return nil

	case TextStartChunk:
		idx := len(a.parts)
		a.parts = append(a.parts, domain.TextPart{
			Text:             "",
			State:            domain.PartStateStreaming,
			ProviderMetadata: domain.CloneMetadata(v.ProviderMetadata),
		})
		a.activeText[v.ID] = idx
		return nil

	case TextDeltaChunk:
		idx, ok := a.activeText[v.ID]
		if !ok {
			return fmt.Errorf("stream: text-delta for missing text part %q", v.ID)
		}
		tp := a.parts[idx].(domain.TextPart)
		tp.Text += v.Delta
		if v.ProviderMetadata != nil {
			tp.ProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = tp
		return nil

	case TextEndChunk:
		idx, ok := a.activeText[v.ID]
		if !ok {
			return fmt.Errorf("stream: text-end for missing text part %q", v.ID)
		}
		tp := a.parts[idx].(domain.TextPart)
		tp.State = domain.PartStateDone
		if v.ProviderMetadata != nil {
			tp.ProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = tp
		delete(a.activeText, v.ID)
		return nil

	case ReasoningStartChunk:
		idx := len(a.parts)
		a.parts = append(a.parts, domain.ReasoningPart{
			ID:               v.ID,
			Text:             "",
			State:            domain.PartStateStreaming,
			ProviderMetadata: domain.CloneMetadata(v.ProviderMetadata),
		})
		a.activeReasoning[v.ID] = idx
		return nil

	case ReasoningDeltaChunk:
		idx, ok := a.activeReasoning[v.ID]
		if !ok {
			return fmt.Errorf("stream: reasoning-delta for missing reasoning part %q", v.ID)
		}
		rp := a.parts[idx].(domain.ReasoningPart)
		rp.Text += v.Delta
		if v.ProviderMetadata != nil {
			rp.ProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = rp
		return nil

	case ReasoningEndChunk:
		idx, ok := a.activeReasoning[v.ID]
		if !ok {
			return fmt.Errorf("stream: reasoning-end for missing reasoning part %q", v.ID)
		}
		rp := a.parts[idx].(domain.ReasoningPart)
		rp.State = domain.PartStateDone
		if v.ProviderMetadata != nil {
			rp.ProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = rp
		delete(a.activeReasoning, v.ID)
		return nil

	case SourceURLChunk:
		a.parts = append(a.parts, domain.SourceURLPart{
			SourceID:         v.SourceID,
			URL:              v.URL,
			Title:            v.Title,
			ProviderMetadata: domain.CloneMetadata(v.ProviderMetadata),
		})
		return nil

	case FileChunk:
		a.parts = append(a.parts, domain.FilePart{
			MediaType:        v.MediaType,
			URL:              v.URL,
			ProviderMetadata: domain.CloneMetadata(v.ProviderMetadata),
		})
		return nil

	case ToolInputStartChunk:
		a.partialTools[v.ToolCallID] = &partialToolCall{
			inputEncoding: v.InputEncoding,
			toolName:      v.ToolName,
			dynamic:       v.Dynamic,
			title:         v.Title,
		}
		a.upsertToolPart(v.ToolCallID, v.Dynamic, func(tp *domain.ToolPart) {
			tp.ToolName = v.ToolName
			tp.ToolCallID = v.ToolCallID
			tp.State = domain.ToolInputStreaming
			tp.Dynamic = v.Dynamic
			if v.Title != "" {
				tp.Title = v.Title
			}
			if v.ProviderExecuted {
				tp.ProviderExecuted = true
			}
			if v.ProviderMetadata != nil {
				tp.CallProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
			}
		})
		return nil

	case ToolInputDeltaChunk:
		partial, ok := a.partialTools[v.ToolCallID]
		if !ok {
			return fmt.Errorf("stream: tool-input-delta for missing tool call %q", v.ToolCallID)
		}
		partial.text += v.InputTextDelta
		a.upsertToolPart(v.ToolCallID, partial.dynamic, func(tp *domain.ToolPart) {
			tp.ToolName = partial.toolName
			tp.ToolCallID = v.ToolCallID
			tp.State = domain.ToolInputStreaming
			tp.Dynamic = partial.dynamic
			tp.RawInput = partial.text
			if partial.title != "" {
				tp.Title = partial.title
			}
			if partial.inputEncoding == "text" {
				if encoded, err := json.Marshal(partial.text); err == nil {
					tp.Input = encoded
				}
			} else if trimmed := bytes.TrimSpace([]byte(partial.text)); len(trimmed) > 0 && json.Valid(trimmed) {
				tp.Input = bytes.Clone(trimmed)
			}
		})
		return nil

	case ToolInputAvailableChunk:
		delete(a.partialTools, v.ToolCallID)
		a.upsertToolPart(v.ToolCallID, v.Dynamic, func(tp *domain.ToolPart) {
			tp.ToolName = v.ToolName
			tp.ToolCallID = v.ToolCallID
			tp.State = domain.ToolInputAvailable
			tp.Dynamic = v.Dynamic
			tp.Input = bytes.Clone(v.Input)
			tp.RawInput = ""
			if v.Title != "" {
				tp.Title = v.Title
			}
			if v.ProviderExecuted {
				tp.ProviderExecuted = true
			}
			if v.ProviderMetadata != nil {
				tp.CallProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
			}
		})
		return nil

	case ToolInputErrorChunk:
		delete(a.partialTools, v.ToolCallID)
		// AI SDK v7 maps tool-input-error to ToolPart state "output-error".
		dynamic := v.Dynamic
		if idx := a.findCurrentStepToolAny(v.ToolCallID); idx >= 0 {
			dynamic = a.parts[idx].(domain.ToolPart).Dynamic
		}
		a.upsertToolPart(v.ToolCallID, dynamic, func(tp *domain.ToolPart) {
			tp.ToolName = v.ToolName
			tp.ToolCallID = v.ToolCallID
			tp.State = domain.ToolOutputError
			tp.Dynamic = dynamic
			tp.Input = bytes.Clone(v.Input)
			tp.RawInput = ""
			tp.ErrorText = v.ErrorText
			if v.Title != "" {
				tp.Title = v.Title
			}
			if v.ProviderExecuted {
				tp.ProviderExecuted = true
			}
			if v.ProviderMetadata != nil {
				tp.CallProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
			}
		})
		return nil

	case ToolApprovalRequestChunk:
		idx := a.findTool(v.ToolCallID)
		if idx < 0 {
			return fmt.Errorf("stream: tool-approval-request for missing tool call %q", v.ToolCallID)
		}
		tp := a.parts[idx].(domain.ToolPart)
		tp.State = domain.ToolApprovalRequested
		tp.Approval = &domain.Approval{
			ID:            v.ApprovalID,
			RequestReason: v.Reason,
		}
		a.parts[idx] = tp
		return nil

	case ToolApprovalResponseChunk:
		idx := a.findToolByApprovalID(v.ApprovalID)
		if idx < 0 {
			return fmt.Errorf("stream: tool-approval-response for missing approval %q", v.ApprovalID)
		}
		tp := a.parts[idx].(domain.ToolPart)
		tp.State = domain.ToolApprovalResponded
		approved := v.Approved
		if tp.Approval == nil {
			tp.Approval = &domain.Approval{ID: v.ApprovalID}
		} else {
			cp := *tp.Approval
			tp.Approval = &cp
		}
		tp.Approval.ID = v.ApprovalID
		tp.Approval.Approved = &approved
		if v.Reason != "" {
			tp.Approval.Reason = v.Reason
		}
		if v.ProviderExecuted != nil {
			tp.ProviderExecuted = *v.ProviderExecuted
		}
		if v.ProviderMetadata != nil {
			tp.CallProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = tp
		return nil

	case ToolOutputAvailableChunk:
		idx := a.findTool(v.ToolCallID)
		if idx < 0 {
			return fmt.Errorf("stream: tool-output-available for missing tool call %q", v.ToolCallID)
		}
		tp := a.parts[idx].(domain.ToolPart)
		tp.State = domain.ToolOutputAvailable
		tp.Output = bytes.Clone(v.Output)
		tp.Preliminary = v.Preliminary
		if v.ProviderExecuted {
			tp.ProviderExecuted = true
		}
		if v.ProviderMetadata != nil {
			tp.ResultProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = tp
		return nil

	case ToolOutputErrorChunk:
		idx := a.findTool(v.ToolCallID)
		if idx < 0 {
			return fmt.Errorf("stream: tool-output-error for missing tool call %q", v.ToolCallID)
		}
		tp := a.parts[idx].(domain.ToolPart)
		tp.State = domain.ToolOutputError
		tp.ErrorText = v.ErrorText
		if v.ProviderExecuted {
			tp.ProviderExecuted = true
		}
		if v.ProviderMetadata != nil {
			tp.ResultProviderMetadata = domain.CloneMetadata(v.ProviderMetadata)
		}
		a.parts[idx] = tp
		return nil

	case ToolOutputDeniedChunk:
		idx := a.findTool(v.ToolCallID)
		if idx < 0 {
			return fmt.Errorf("stream: tool-output-denied for missing tool call %q", v.ToolCallID)
		}
		tp := a.parts[idx].(domain.ToolPart)
		tp.State = domain.ToolOutputDenied
		a.parts[idx] = tp
		return nil

	case DataThoughtChunk:
		part := domain.ThoughtPart{ID: v.ID, Index: v.Data.Index, DurationMs: v.Data.DurationMs, Lines: slices.Clone(v.Data.Lines), Starts: slices.Clone(v.Data.Starts)}
		for i, existing := range a.parts {
			if tp, ok := existing.(domain.ThoughtPart); ok && tp.ID == v.ID {
				a.parts[i] = part
				return nil
			}
		}
		a.parts = append(a.parts, part)
		return nil

	case DataArtifactChunk:
		if v.Transient {
			return nil
		}
		part := domain.ArtifactPart{
			ID:         v.ID,
			ArtifactID: v.Data.ArtifactID,
			Version:    v.Data.Version,
			Title:      v.Data.Title,
			Kind:       v.Data.Kind,
		}
		if v.ID != "" {
			for i, existing := range a.parts {
				if ap, ok := existing.(domain.ArtifactPart); ok && ap.ID == v.ID {
					a.parts[i] = part
					return nil
				}
			}
		}
		a.parts = append(a.parts, part)
		return nil

	default:
		return fmt.Errorf("stream: unsupported chunk %T", c)
	}
}

func (a *Assembler) currentStepStartIndex() int {
	for i := len(a.parts) - 1; i >= 0; i-- {
		if _, ok := a.parts[i].(domain.StepStartPart); ok {
			return i + 1
		}
	}
	return 0
}

func (a *Assembler) findCurrentStepTool(toolCallID string, dynamic bool) int {
	start := a.currentStepStartIndex()
	for i := start; i < len(a.parts); i++ {
		if tp, ok := a.parts[i].(domain.ToolPart); ok && tp.ToolCallID == toolCallID && tp.Dynamic == dynamic {
			return i
		}
	}
	return -1
}

func (a *Assembler) findCurrentStepToolAny(toolCallID string) int {
	start := a.currentStepStartIndex()
	for i := start; i < len(a.parts); i++ {
		if tp, ok := a.parts[i].(domain.ToolPart); ok && tp.ToolCallID == toolCallID {
			return i
		}
	}
	return -1
}

func (a *Assembler) findTool(toolCallID string) int {
	if idx := a.findCurrentStepToolAny(toolCallID); idx >= 0 {
		return idx
	}
	for i := len(a.parts) - 1; i >= 0; i-- {
		if tp, ok := a.parts[i].(domain.ToolPart); ok && tp.ToolCallID == toolCallID {
			return i
		}
	}
	return -1
}

func (a *Assembler) findToolByApprovalID(approvalID string) int {
	for i, p := range a.parts {
		if tp, ok := p.(domain.ToolPart); ok && tp.Approval != nil && tp.Approval.ID == approvalID {
			return i
		}
	}
	return -1
}

func (a *Assembler) upsertToolPart(toolCallID string, dynamic bool, mutate func(*domain.ToolPart)) {
	if idx := a.findCurrentStepTool(toolCallID, dynamic); idx >= 0 {
		tp := a.parts[idx].(domain.ToolPart)
		mutate(&tp)
		a.parts[idx] = tp
		return
	}
	var tp domain.ToolPart
	mutate(&tp)
	a.parts = append(a.parts, tp)
}
