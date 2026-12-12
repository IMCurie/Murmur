package gemini_test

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
	"github.com/IMCurie/ai-chatbot/internal/provider/gemini"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func fixturePath(t *testing.T, elems ...string) string {
	t.Helper()
	parts := append([]string{"..", "..", "..", "testdata", "fixtures", "gemini"}, elems...)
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

func TestGeminiFixtures(t *testing.T) {
	t.Run("plain_text", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Goog-Api-Key") != "gem-test-key" {
				t.Errorf("missing gemini api key header")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model:  "gemini-2.5-flash",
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
		if res.Finish != provider.FinishStop || res.Usage.InputTokens != 12 || res.Usage.OutputTokens != 5 {
			t.Fatalf("unexpected StepResult: %+v", res)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "plain-text", "expected_chunks.json"))
		if len(parts) != 1 || parts[0].(domain.TextPart).Text != "Hello from Gemini!" {
			t.Fatalf("unexpected assembled parts: %+v", parts)
		}
	})

	t.Run("reasoning_and_thought_signature_round_trip", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "reasoning", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		plainData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var count atomic.Int32
		var secondReq []byte
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := count.Add(1)
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			if n == 2 {
				secondReq = body
				_, _ = w.Write(plainData)
				return
			}
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model:   "gemini-2.5-pro",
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
			Model: "gemini-2.5-pro",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "17 * 23?"}}},
				{Role: domain.RoleAssistant, Parts: turn1Parts},
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Add 9."}}},
			},
		}, func(c stream.Chunk) error { return nil })
		if err != nil {
			t.Fatalf("turn 2 error: %v", err)
		}
		reqStr := string(secondReq)
		if !strings.Contains(reqStr, `"thought":true`) || !strings.Contains(reqStr, `"thoughtSignature":"Z2VtaW5pLXNpZy1ieXRlcw=="`) {
			t.Fatalf("turn 2 request missing verbatim thoughtSignature: %s", reqStr)
		}
	})

	t.Run("web_search_grounding", func(t *testing.T) {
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

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model:       "gemini-2.5-flash",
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
		if !strings.Contains(string(capturedReq), `"googleSearch"`) {
			t.Fatalf("request missing googleSearch tool: %s", capturedReq)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "web-search", "expected_chunks.json"))
		if len(parts) != 4 {
			t.Fatalf("expected 4 assembled parts (text + tool + 2 sources), got %d: %+v", len(parts), parts)
		}
	})

	t.Run("single_tool_call_with_signature", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "tool-call", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "gemini-2.5-flash",
			Tools: []provider.ToolSpec{{
				Name:        "get_weather",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`),
			}},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Weather in Tokyo?"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil || res.Finish != provider.FinishToolCalls {
			t.Fatalf("Step = (%+v, %v)", res, err)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "tool-call", "expected_chunks.json"))
		tp := parts[0].(domain.ToolPart)
		if tp.CallProviderMetadata["google"]["thoughtSignature"] != "ZmMtc2lnLWJ5dGVz" {
			t.Fatalf("expected thoughtSignature in CallProviderMetadata, got %+v", tp.CallProviderMetadata)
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

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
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
			Model: "gemini-2.5-flash",
			Tools: []provider.ToolSpec{{Name: "get_weather"}},
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Weather in Tokyo?"}}},
			},
		}

		res1, err := a.Step(context.Background(), req, emit)
		if err != nil || res1.Finish != provider.FinishToolCalls {
			t.Fatalf("step 1 = (%+v, %v)", res1, err)
		}
		if err := emit(stream.ToolOutputAvailableChunk{
			ToolCallID: "call_gem_ms1",
			Output:     json.RawMessage(`{"tempC":18,"condition":"sunny"}`),
		}); err != nil {
			t.Fatal(err)
		}

		req.History = append(req.History, domain.Message{Role: domain.RoleAssistant, Parts: asm.Parts()})
		res2, err := a.Step(context.Background(), req, emit)
		if err != nil || res2.Finish != provider.FinishStop {
			t.Fatalf("step 2 = (%+v, %v)", res2, err)
		}
		if !strings.Contains(string(step2Req), `"functionResponse"`) || !strings.Contains(string(step2Req), `"call_gem_ms1"`) {
			t.Fatalf("step 2 request missing functionResponse: %s", step2Req)
		}
		assertChunksMatchGolden(t, allChunks, fixturePath(t, "multi-step-tool", "expected_chunks.json"))
	})

	t.Run("mid_stream_abort", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Partial\"}],\"role\":\"model\"},\"index\":0}]}\n\n"))
			flusher.Flush()
			<-r.Context().Done()
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		asm := stream.NewAssembler(nil)
		_, err = a.Step(ctx, provider.StepRequest{
			Model: "gemini-2.5-flash",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Long"}}},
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
		if parts := asm.Parts(); len(parts) != 1 || parts[0].(domain.TextPart).Text != "Partial" {
			t.Fatalf("unexpected partial parts: %+v", parts)
		}
	})

	t.Run("provider_error", func(t *testing.T) {
		errBody, err := os.ReadFile(fixturePath(t, "provider-error", "response.json"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write(errBody)
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "bad-key")
		if err != nil {
			t.Fatal(err)
		}

		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "gemini-2.5-flash",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}},
			},
		}, func(c stream.Chunk) error { return nil })
		if err == nil || res.Finish != provider.FinishError {
			t.Fatalf("expected error, got (%+v, %v)", res, err)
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

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}

		pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2d8AAAAASUVORK5CYII=")
		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model: "gemini-2.5-flash",
			LoadAttachment: func(u string) (string, []byte, error) {
				if strings.HasSuffix(u, "png") {
					return "image/png", pngBytes, nil
				}
				return "application/pdf", []byte("%PDF-1.4"), nil
			},
			History: []domain.Message{
				{
					Role: domain.RoleUser,
					Parts: []domain.Part{
						domain.TextPart{Text: "Look"},
						domain.FilePart{MediaType: "image/png", Filename: "p.png", URL: "attachment://png"},
						domain.FilePart{MediaType: "application/pdf", Filename: "d.pdf", URL: "attachment://pdf"},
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
		if !strings.Contains(reqStr, `"mimeType":"image/png"`) || !strings.Contains(reqStr, `"mimeType":"application/pdf"`) {
			t.Fatalf("request missing inlineData image/pdf parts: %s", reqStr)
		}
		assertChunksMatchGolden(t, chunks, fixturePath(t, "image-input", "expected_chunks.json"))
	})

	t.Run("validate_and_list_models", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"models": [
					{
						"name": "models/gemini-2.5-pro",
						"displayName": "Gemini 2.5 Pro",
						"inputTokenLimit": 1048576,
						"supportedGenerationMethods": ["generateContent"],
						"thinking": true
					}
				]
			}`))
		}))
		defer srv.Close()

		a, err := gemini.New(domain.ProviderConfig{
			ID:      "p-gem",
			Kind:    domain.ProviderGoogle,
			BaseURL: srv.URL,
		}, "gem-test-key")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Validate(context.Background()); err != nil {
			t.Fatalf("Validate: %v", err)
		}
		models, err := a.ListModels(context.Background())
		if err != nil {
			t.Fatalf("ListModels: %v", err)
		}
		if len(models) != 1 || models[0].Ref.Model != "gemini-2.5-pro" || !models[0].Caps.Reasoning {
			t.Fatalf("unexpected models: %+v", models)
		}
	})
}
