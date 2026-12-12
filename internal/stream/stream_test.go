package stream

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

func TestChunkJSONRoundTrip(t *testing.T) {
	approved := true
	chunks := []Chunk{
		StartChunk{MessageID: "m1"},
		StartStepChunk{},
		FinishStepChunk{},
		FinishChunk{FinishReason: "stop"},
		AbortChunk{Reason: "user"},
		ErrorChunk{ErrorText: "boom"},
		TextStartChunk{ID: "t1"},
		TextDeltaChunk{ID: "t1", Delta: "hi"},
		TextEndChunk{ID: "t1"},
		ReasoningStartChunk{ID: "r1"},
		ReasoningDeltaChunk{ID: "r1", Delta: "hmm"},
		ReasoningEndChunk{ID: "r1", ProviderMetadata: domain.Metadata{"anthropic": {"signature": "s"}}},
		SourceURLChunk{SourceID: "s1", URL: "https://example.com", Title: "Ex"},
		FileChunk{URL: "attachment://123", MediaType: "image/png"},
		ToolInputStartChunk{ToolCallID: "c1", ToolName: "search"},
		ToolInputDeltaChunk{ToolCallID: "c1", InputTextDelta: `{"q":"a"}`},
		ToolInputAvailableChunk{ToolCallID: "c1", ToolName: "search", Input: json.RawMessage(`{"q":"a"}`)},
		ToolInputErrorChunk{ToolCallID: "c2", ToolName: "search", ErrorText: "bad input"},
		ToolApprovalRequestChunk{ApprovalID: "a1", ToolCallID: "c1", Reason: "needs approval"},
		ToolApprovalResponseChunk{ApprovalID: "a1", Approved: true, Reason: "yes", ProviderExecuted: &approved},
		ToolOutputAvailableChunk{ToolCallID: "c1", Output: json.RawMessage(`{"ok":true}`)},
		ToolOutputErrorChunk{ToolCallID: "c2", ErrorText: "failed"},
		ToolOutputDeniedChunk{ToolCallID: "c3"},
		DataArtifactChunk{
			ID: "art_1",
			Data: ArtifactData{
				ArtifactID: "art_1",
				Version:    1,
				Title:      "Demo",
				Kind:       domain.ArtifactHTML,
			},
		},
	}

	for _, c := range chunks {
		raw, err := MarshalChunk(c)
		if err != nil {
			t.Fatalf("MarshalChunk(%T): %v", c, err)
		}
		got, err := UnmarshalChunk(raw)
		if err != nil {
			t.Fatalf("UnmarshalChunk(%s): %v", raw, err)
		}
		if got.ChunkType() != c.ChunkType() {
			t.Fatalf("chunk type = %q, want %q", got.ChunkType(), c.ChunkType())
		}
		raw2, err := MarshalChunk(got)
		if err != nil {
			t.Fatalf("re-MarshalChunk(%T): %v", got, err)
		}
		if string(raw2) != string(raw) {
			t.Fatalf("round-trip mismatch for %s:\ngot:  %s\nwant: %s", c.ChunkType(), raw2, raw)
		}
	}
}

func TestAssemblerContractFixture(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "testdata", "stream-contract.json")
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture struct {
		Scenarios []struct {
			Name          string            `json:"name"`
			Chunks        []json.RawMessage `json:"chunks"`
			ExpectedParts json.RawMessage   `json:"expectedParts"`
		} `json:"scenarios"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	for _, sc := range fixture.Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			asm := NewAssembler(nil)
			for i, raw := range sc.Chunks {
				chunk, err := UnmarshalChunk(raw)
				if err != nil {
					t.Fatalf("chunk[%d] unmarshal: %v", i, err)
				}
				remarshaled, err := MarshalChunk(chunk)
				if err != nil {
					t.Fatalf("chunk[%d] marshal: %v", i, err)
				}
				var origAny, reAny any
				if err := json.Unmarshal(raw, &origAny); err != nil {
					t.Fatalf("chunk[%d] orig json: %v", i, err)
				}
				if err := json.Unmarshal(remarshaled, &reAny); err != nil {
					t.Fatalf("chunk[%d] remarshaled json: %v", i, err)
				}
				if !reflect.DeepEqual(reAny, origAny) {
					t.Fatalf("chunk[%d] wire JSON drift:\ngot:  %s\nwant: %s", i, remarshaled, raw)
				}
				if err := asm.Apply(chunk); err != nil {
					t.Fatalf("chunk[%d] (%s) apply: %v", i, chunk.ChunkType(), err)
				}
			}

			gotBytes, err := domain.MarshalParts(asm.Parts())
			if err != nil {
				t.Fatalf("MarshalParts: %v", err)
			}

			var gotAny, wantAny any
			if err := json.Unmarshal(gotBytes, &gotAny); err != nil {
				t.Fatalf("unmarshal got: %v", err)
			}
			if err := json.Unmarshal(sc.ExpectedParts, &wantAny); err != nil {
				t.Fatalf("unmarshal want: %v", err)
			}
			if !reflect.DeepEqual(gotAny, wantAny) {
				t.Fatalf("assembled parts mismatch:\ngot:  %s\nwant: %s", gotBytes, sc.ExpectedParts)
			}
		})
	}
}

func TestAssemblerEdgeCases(t *testing.T) {
	t.Run("missing_start_errors", func(t *testing.T) {
		asm := NewAssembler(nil)
		if err := asm.Apply(TextDeltaChunk{ID: "t1", Delta: "x"}); err == nil {
			t.Error("expected error for text-delta without text-start")
		}
		if err := asm.Apply(ReasoningEndChunk{ID: "r1"}); err == nil {
			t.Error("expected error for reasoning-end without reasoning-start")
		}
		if err := asm.Apply(ToolInputDeltaChunk{ToolCallID: "c1", InputTextDelta: "{"}); err == nil {
			t.Error("expected error for tool-input-delta without tool-input-start")
		}
		if err := asm.Apply(ToolOutputAvailableChunk{ToolCallID: "c1", Output: json.RawMessage(`{}`)}); err == nil {
			t.Error("expected error for tool-output-available for unknown call")
		}
		if err := asm.Apply(ToolApprovalResponseChunk{ApprovalID: "a1", Approved: true}); err == nil {
			t.Error("expected error for tool-approval-response for unknown approval")
		}
	})

	t.Run("tool_input_error_and_denied", func(t *testing.T) {
		asm := NewAssembler(nil)
		mustApply := func(c Chunk) {
			t.Helper()
			if err := asm.Apply(c); err != nil {
				t.Fatalf("apply %s: %v", c.ChunkType(), err)
			}
		}
		mustApply(ToolInputErrorChunk{
			ToolCallID: "bad_call",
			ToolName:   "run_command",
			Input:      json.RawMessage(`{"cmd":123}`),
			ErrorText:  "cmd must be string",
		})
		mustApply(ToolInputAvailableChunk{
			ToolCallID: "denied_call",
			ToolName:   "run_command",
			Input:      json.RawMessage(`{"cmd":"rm -rf"}`),
		})
		mustApply(ToolApprovalRequestChunk{ApprovalID: "a2", ToolCallID: "denied_call"})
		mustApply(ToolApprovalResponseChunk{ApprovalID: "a2", Approved: false, Reason: "no"})
		mustApply(ToolOutputDeniedChunk{ToolCallID: "denied_call"})
		mustApply(DataArtifactChunk{
			ID:        "transient",
			Transient: true,
			Data:      ArtifactData{ArtifactID: "t", Version: 1, Title: "T", Kind: domain.ArtifactHTML},
		})

		parts := asm.Parts()
		if len(parts) != 2 {
			t.Fatalf("len(parts) = %d, want 2", len(parts))
		}
		p0 := parts[0].(domain.ToolPart)
		if p0.State != domain.ToolOutputError || p0.ErrorText != "cmd must be string" {
			t.Fatalf("unexpected tool-input-error part: %+v", p0)
		}
		p1 := parts[1].(domain.ToolPart)
		if p1.State != domain.ToolOutputDenied || p1.Approval == nil || p1.Approval.Approved == nil || *p1.Approval.Approved {
			t.Fatalf("unexpected tool-output-denied part: %+v", p1)
		}
	})

	t.Run("continuation_from_initial_parts", func(t *testing.T) {
		initial := []domain.Part{
			domain.StepStartPart{},
			domain.ToolPart{
				ToolName:   "run_command",
				ToolCallID: "call_resume",
				State:      domain.ToolApprovalRequested,
				Input:      json.RawMessage(`{"cmd":"ls"}`),
				Approval:   &domain.Approval{ID: "appr_resume"},
			},
		}
		asm := NewAssembler(initial)
		if err := asm.Apply(ToolApprovalResponseChunk{ApprovalID: "appr_resume", Approved: true}); err != nil {
			t.Fatalf("apply approval response: %v", err)
		}
		if err := asm.Apply(ToolOutputAvailableChunk{ToolCallID: "call_resume", Output: json.RawMessage(`{"stdout":"a.txt"}`)}); err != nil {
			t.Fatalf("apply tool output: %v", err)
		}
		parts := asm.Parts()
		tp := parts[1].(domain.ToolPart)
		if tp.State != domain.ToolOutputAvailable || string(tp.Output) != `{"stdout":"a.txt"}` {
			t.Fatalf("unexpected resumed tool part: %+v", tp)
		}
		if initial[1].(domain.ToolPart).State != domain.ToolApprovalRequested {
			t.Fatalf("initial slice mutated")
		}
	})
}
