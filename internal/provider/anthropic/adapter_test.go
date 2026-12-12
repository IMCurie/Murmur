package anthropic_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/provider/anthropic"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func fixturePath(t *testing.T, elems ...string) string {
	t.Helper()
	parts := append([]string{"..", "..", "..", "testdata", "fixtures", "anthropic"}, elems...)
	return filepath.Join(parts...)
}

func assertChunksMatchGolden(t *testing.T, got []stream.Chunk, goldenPath string) []domain.Part {
	t.Helper()
	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden %s: %v", goldenPath, err)
	}
	var wantRaw []json.RawMessage
	if err := json.Unmarshal(wantBytes, &wantRaw); err != nil {
		t.Fatalf("unmarshal golden %s: %v", goldenPath, err)
	}

	asm := stream.NewAssembler(nil)
	gotRaw := make([]json.RawMessage, 0, len(got))
	for i, c := range got {
		b, err := stream.MarshalChunk(c)
		if err != nil {
			t.Fatalf("marshal chunk[%d] (%T): %v", i, c, err)
		}
		gotRaw = append(gotRaw, b)
		if err := asm.Apply(c); err != nil {
			t.Fatalf("assembler apply chunk[%d] (%s): %v", i, c.ChunkType(), err)
		}
	}

	var gotAny, wantAny any
	gb, _ := json.Marshal(gotRaw)
	wb, _ := json.Marshal(wantRaw)
	_ = json.Unmarshal(gb, &gotAny)
	_ = json.Unmarshal(wb, &wantAny)
	if !reflect.DeepEqual(gotAny, wantAny) {
		t.Fatalf("chunks mismatch vs %s:\ngot:  %s\nwant: %s", goldenPath, gb, wb)
	}
	return asm.Parts()
}

func TestAnthropicFixtures(t *testing.T) {
	t.Run("plain_text", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Key") != "sk-ant-test" {
				t.Errorf("missing api key header")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model:  "claude-sonnet-4-5-20250929",
			System: "Be concise.",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Step error: %v", err)
		}
		if res.Finish != provider.FinishStop {
			t.Fatalf("Finish = %q, want %q", res.Finish, provider.FinishStop)
		}
		if res.Usage.InputTokens != 14 || res.Usage.OutputTokens != 6 {
			t.Fatalf("Usage = %+v, want {14 6}", res.Usage)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "plain-text", "expected_chunks.json"))
		if len(parts) != 1 || parts[0].(domain.TextPart).Text != "Hello from Claude!" {
			t.Fatalf("unexpected assembled parts: %+v", parts)
		}
	})

	t.Run("reasoning_and_signature_round_trip", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "reasoning", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		plainData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var callCount atomic.Int32
		var secondReqBody []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := callCount.Add(1)
			body, _ := io.ReadAll(r.Body)
			if n == 2 {
				secondReqBody = body
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write(plainData)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model:   "claude-sonnet-4-5-20250929",
			Options: provider.ModelOptions{ReasoningEffort: "low"},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "17 * 23?"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("turn 1 error: %v", err)
		}
		turn1Parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "reasoning", "expected_chunks.json"))

		_, err = a.Step(context.Background(), provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "17 * 23?"}}},
				{Role: domain.RoleAssistant, Parts: turn1Parts},
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Add 9."}}},
			},
		}, func(c stream.Chunk) error { return nil })
		if err != nil {
			t.Fatalf("turn 2 error: %v", err)
		}

		var reqJSON map[string]any
		if err := json.Unmarshal(secondReqBody, &reqJSON); err != nil {
			t.Fatalf("decode turn 2 request: %v", err)
		}
		raw := string(secondReqBody)
		if !strings.Contains(raw, `"signature":"EqoBCgIYAhIMsig_part_2"`) {
			t.Fatalf("turn 2 request missing verbatim thinking signature: %s", raw)
		}
		if !strings.Contains(raw, `"type":"redacted_thinking"`) || !strings.Contains(raw, `"data":"ErUBCkYIARgCKkBredactedPayload"`) {
			t.Fatalf("turn 2 request missing verbatim redacted_thinking block: %s", raw)
		}
	})

	t.Run("web_search_with_citations", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "web-search", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var capturedReq []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model:       "claude-sonnet-4-5-20250929",
			NativeTools: []provider.NativeTool{{Kind: provider.NativeWebSearch}},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Latest Go release?"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Step error: %v", err)
		}
		if res.Finish != provider.FinishStop {
			t.Fatalf("Finish = %q, want stop", res.Finish)
		}
		if !strings.Contains(string(capturedReq), `"web_search_20250305"`) {
			t.Fatalf("request did not include native web search tool: %s", capturedReq)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "web-search", "expected_chunks.json"))
		tp, ok := parts[0].(domain.ToolPart)
		if !ok || !tp.ProviderExecuted || tp.State != domain.ToolOutputAvailable {
			t.Fatalf("expected provider-executed ToolPart with output-available, got %+v", parts[0])
		}
	})

	t.Run("single_tool_call", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "tool-call", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			Tools: []provider.ToolSpec{{
				Name:        "get_weather",
				Description: "Get weather",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`),
			}},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Weather in Tokyo?"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Step error: %v", err)
		}
		if res.Finish != provider.FinishToolCalls {
			t.Fatalf("Finish = %q, want tool-calls", res.Finish)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "tool-call", "expected_chunks.json"))
		tp := parts[0].(domain.ToolPart)
		if tp.ToolName != "get_weather" || tp.State != domain.ToolInputAvailable {
			t.Fatalf("unexpected tool part: %+v", tp)
		}
	})

	t.Run("multi_step_tool_call", func(t *testing.T) {
		step1Data, err := os.ReadFile(fixturePath(t, "multi-step-tool", "step_1.sse"))
		if err != nil {
			t.Fatal(err)
		}
		step2Data, err := os.ReadFile(fixturePath(t, "multi-step-tool", "step_2.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var stepCount atomic.Int32
		var step2Req []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := stepCount.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			if n == 1 {
				_, _ = w.Write(step1Data)
				return
			}
			step2Req, _ = io.ReadAll(r.Body)
			_, _ = w.Write(step2Data)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		asm := stream.NewAssembler(nil)
		var allChunks []stream.Chunk
		emit := func(c stream.Chunk) error {
			allChunks = append(allChunks, c)
			return asm.Apply(c)
		}

		req := provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			Tools: []provider.ToolSpec{{
				Name:        "get_weather",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`),
			}},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Weather in Tokyo?"}}},
			},
		}

		res1, err := a.Step(context.Background(), req, emit)
		if err != nil || res1.Finish != provider.FinishToolCalls {
			t.Fatalf("step 1 = (%+v, %v)", res1, err)
		}
		if err := emit(stream.ToolOutputAvailableChunk{
			ToolCallID: "toolu_step1",
			Output:     json.RawMessage(`{"tempC":18,"condition":"sunny"}`),
		}); err != nil {
			t.Fatal(err)
		}

		req.History = append(req.History, domain.Message{
			Role:  domain.RoleAssistant,
			Parts: asm.Parts(),
		})
		res2, err := a.Step(context.Background(), req, emit)
		if err != nil || res2.Finish != provider.FinishStop {
			t.Fatalf("step 2 = (%+v, %v)", res2, err)
		}
		if !strings.Contains(string(step2Req), `"type":"tool_result"`) || !strings.Contains(string(step2Req), `"tool_use_id":"toolu_step1"`) {
			t.Fatalf("step 2 request missing tool_result: %s", step2Req)
		}
		assertChunksMatchGolden(t, allChunks, fixturePath(t, "multi-step-tool", "expected_chunks.json"))
	})

	t.Run("mid_stream_abort", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_abort\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"claude-sonnet-4-5-20250929\",\"usage\":{\"input_tokens\":5,\"output_tokens\":1}}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n"))
			_, _ = w.Write([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Partial\"}}\n\n"))
			flusher.Flush()
			<-r.Context().Done()
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		asm := stream.NewAssembler(nil)
		_, err = a.Step(ctx, provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Long answer"}}},
			},
		}, func(c stream.Chunk) error {
			if err := asm.Apply(c); err != nil {
				return err
			}
			if _, ok := c.(stream.TextDeltaChunk); ok {
				cancel()
			}
			return nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		parts := asm.Parts()
		if len(parts) != 1 || parts[0].(domain.TextPart).Text != "Partial" {
			t.Fatalf("expected partial text preserved in assembler, got %+v", parts)
		}
	})

	t.Run("provider_error", func(t *testing.T) {
		errBody, err := os.ReadFile(fixturePath(t, "provider-error", "response.json"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write(errBody)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "bad-key")
		if err != nil {
			t.Fatal(err)
		}

		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}},
			},
		}, func(c stream.Chunk) error { return nil })
		if err == nil {
			t.Fatal("expected error for 401 response")
		}
		if res.Finish != provider.FinishError {
			t.Fatalf("Finish = %q, want error", res.Finish)
		}
	})

	t.Run("image_and_pdf_input", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "image-input", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var capturedReq []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2d8AAAAASUVORK5CYII=")
		pdfBytes := []byte("%PDF-1.4\n%%EOF")

		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model: "claude-sonnet-4-5-20250929",
			LoadAttachment: func(u string) (string, []byte, error) {
				if strings.HasSuffix(u, "png") {
					return "image/png", pngBytes, nil
				}
				return "application/pdf", pdfBytes, nil
			},
			History: []domain.Message{
				{
					Role: domain.RoleUser,
					Parts: []domain.Part{
						domain.TextPart{Text: "Describe both."},
						domain.FilePart{MediaType: "image/png", Filename: "p.png", URL: "attachment://png"},
						domain.FilePart{MediaType: "application/pdf", Filename: "doc.pdf", URL: "attachment://pdf"},
					},
				},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Step error: %v", err)
		}
		reqStr := string(capturedReq)
		if !strings.Contains(reqStr, `"type":"image"`) || !strings.Contains(reqStr, `"media_type":"image/png"`) {
			t.Fatalf("request missing image block: %s", reqStr)
		}
		if !strings.Contains(reqStr, `"type":"document"`) || !strings.Contains(reqStr, `"media_type":"application/pdf"`) {
			t.Fatalf("request missing PDF document block: %s", reqStr)
		}
		assertChunksMatchGolden(t, chunks, fixturePath(t, "image-input", "expected_chunks.json"))
	})

	t.Run("validate_and_list_models", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/models" {
				t.Errorf("unexpected path %q", r.URL.Path)
			}
			if r.Header.Get("X-Custom") != "hello" {
				t.Errorf("missing custom header")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"data": [
					{
						"id": "claude-sonnet-4-5-20250929",
						"type": "model",
						"display_name": "Claude Sonnet 4.5",
						"created_at": "2025-09-29T00:00:00Z",
						"max_input_tokens": 200000,
						"max_tokens": 64000,
						"capabilities": {
							"image_input": {"supported": true},
							"pdf_input": {"supported": true},
							"thinking": {"supported": true},
							"server_tools": {"supported": true, "web_search": {"supported": true}}
						}
					}
				],
				"has_more": false,
				"first_id": "claude-sonnet-4-5-20250929",
				"last_id": "claude-sonnet-4-5-20250929"
			}`))
		}))
		defer srv.Close()

		a, err := anthropic.New(domain.ProviderConfig{
			ID:      "p-ant",
			Kind:    domain.ProviderAnthropic,
			BaseURL: srv.URL,
			Headers: map[string]string{"X-Custom": "hello"},
		}, "sk-ant-test")
		if err != nil {
			t.Fatal(err)
		}

		if err := a.Validate(context.Background()); err != nil {
			t.Fatalf("Validate error: %v", err)
		}
		models, err := a.ListModels(context.Background())
		if err != nil {
			t.Fatalf("ListModels error: %v", err)
		}
		if len(models) != 1 || models[0].Ref.Model != "claude-sonnet-4-5-20250929" || !models[0].Caps.Reasoning || !models[0].Caps.NativeWebSearch {
			t.Fatalf("unexpected models: %+v", models)
		}
	})
}
