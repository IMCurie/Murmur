package openaichat_test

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
	"github.com/IMCurie/ai-chatbot/internal/provider/openaichat"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func fixturePath(t *testing.T, elems ...string) string {
	t.Helper()
	parts := append([]string{"..", "..", "..", "testdata", "fixtures", "openaichat"}, elems...)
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

func TestOpenAIChatFixtures(t *testing.T) {
	t.Run("plain_text_and_ollama_optional_key", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		var sawAuth string
		var sawCustom string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sawAuth = r.Header.Get("Authorization")
			sawCustom = r.Header.Get("X-Title")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-ollama",
			Kind:    domain.ProviderOllama,
			BaseURL: srv.URL,
			Headers: map[string]string{"X-Title": "MyApp"},
		}, "")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model:  "llama3.2",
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
		if sawAuth != "" {
			t.Fatalf("expected empty Authorization header for keyless Ollama, got %q", sawAuth)
		}
		if sawCustom != "MyApp" {
			t.Fatalf("expected custom header X-Title=MyApp, got %q", sawCustom)
		}
		if res.Finish != provider.FinishStop || res.Usage.InputTokens != 11 || res.Usage.OutputTokens != 4 {
			t.Fatalf("unexpected StepResult: %+v", res)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "plain-text", "expected_chunks.json"))
		if len(parts) != 1 || parts[0].(domain.TextPart).Text != "Hello from Chat!" {
			t.Fatalf("unexpected assembled parts: %+v", parts)
		}
	})

	t.Run("reasoning_deltas", func(t *testing.T) {
		sseData, err := os.ReadFile(fixturePath(t, "reasoning", "response.sse"))
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(sseData)
		}))
		defer srv.Close()

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-ds",
			Kind:    domain.ProviderDeepSeek,
			BaseURL: srv.URL,
		}, "sk-ds-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "deepseek-reasoner",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "17 * 23?"}}},
			},
		}, func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil || res.Finish != provider.FinishStop {
			t.Fatalf("Step = (%+v, %v)", res, err)
		}
		parts := assertChunksMatchGolden(t, chunks, fixturePath(t, "reasoning", "expected_chunks.json"))
		if len(parts) != 2 || parts[0].(domain.ReasoningPart).Text != "17 * 20 = 340. 17 * 3 = 51." {
			t.Fatalf("unexpected assembled parts: %+v", parts)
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

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-or",
			Kind:    domain.ProviderOpenRouter,
			BaseURL: srv.URL,
		}, "sk-or-test")
		if err != nil {
			t.Fatal(err)
		}

		var chunks []stream.Chunk
		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "deepseek/deepseek-chat",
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
		assertChunksMatchGolden(t, chunks, fixturePath(t, "tool-call", "expected_chunks.json"))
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

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-ds",
			Kind:    domain.ProviderDeepSeek,
			BaseURL: srv.URL,
		}, "sk-ds-test")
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
			Model: "deepseek-chat",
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
			ToolCallID: "call_chat_ms1",
			Output:     json.RawMessage(`{"tempC":18,"condition":"sunny"}`),
		}); err != nil {
			t.Fatal(err)
		}

		req.History = append(req.History, domain.Message{Role: domain.RoleAssistant, Parts: asm.Parts()})
		res2, err := a.Step(context.Background(), req, emit)
		if err != nil || res2.Finish != provider.FinishStop {
			t.Fatalf("step 2 = (%+v, %v)", res2, err)
		}
		if !strings.Contains(string(step2Req), `"role":"tool"`) || !strings.Contains(string(step2Req), `"tool_call_id":"call_chat_ms1"`) {
			t.Fatalf("step 2 request missing tool message: %s", step2Req)
		}
		assertChunksMatchGolden(t, allChunks, fixturePath(t, "multi-step-tool", "expected_chunks.json"))
	})

	t.Run("mid_stream_abort", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)
			_, _ = w.Write([]byte("data: {\"id\":\"chatcmpl-abort\",\"object\":\"chat.completion.chunk\",\"created\":1734000000,\"model\":\"deepseek-chat\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"Partial\"},\"finish_reason\":null}]}\n\n"))
			flusher.Flush()
			<-r.Context().Done()
		}))
		defer srv.Close()

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-ds",
			Kind:    domain.ProviderDeepSeek,
			BaseURL: srv.URL,
		}, "sk-ds-test")
		if err != nil {
			t.Fatal(err)
		}

		asm := stream.NewAssembler(nil)
		_, err = a.Step(ctx, provider.StepRequest{
			Model: "deepseek-chat",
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
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write(errBody)
		}))
		defer srv.Close()

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-compat",
			Kind:    domain.ProviderOpenAICompatible,
			BaseURL: srv.URL,
		}, "bad-key")
		if err != nil {
			t.Fatal(err)
		}

		res, err := a.Step(context.Background(), provider.StepRequest{
			Model: "custom-model",
			History: []domain.Message{
				{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}},
			},
		}, func(c stream.Chunk) error { return nil })
		if err == nil || res.Finish != provider.FinishError {
			t.Fatalf("expected error, got (%+v, %v)", res, err)
		}
	})

	t.Run("image_input", func(t *testing.T) {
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

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-or",
			Kind:    domain.ProviderOpenRouter,
			BaseURL: srv.URL,
		}, "sk-or-test")
		if err != nil {
			t.Fatal(err)
		}

		pngBytes, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2d8AAAAASUVORK5CYII=")
		var chunks []stream.Chunk
		_, err = a.Step(context.Background(), provider.StepRequest{
			Model: "openai/gpt-4o-mini",
			LoadAttachment: func(u string) (string, []byte, error) {
				return "image/png", pngBytes, nil
			},
			History: []domain.Message{
				{
					Role: domain.RoleUser,
					Parts: []domain.Part{
						domain.TextPart{Text: "Describe"},
						domain.FilePart{MediaType: "image/png", Filename: "p.png", URL: "attachment://png"},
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
		if !strings.Contains(string(capturedReq), `"type":"image_url"`) || !strings.Contains(string(capturedReq), `data:image/png;base64,`) {
			t.Fatalf("request missing image_url data URI: %s", capturedReq)
		}
		assertChunksMatchGolden(t, chunks, fixturePath(t, "image-input", "expected_chunks.json"))
	})

	t.Run("validate_and_list_models", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"deepseek-reasoner","object":"model","created":1734000000,"owned_by":"deepseek"}]}`))
		}))
		defer srv.Close()

		a, err := openaichat.New(domain.ProviderConfig{
			ID:      "p-ds",
			Kind:    domain.ProviderDeepSeek,
			BaseURL: srv.URL,
		}, "sk-ds-test")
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
		if len(models) != 1 || models[0].Ref.Model != "deepseek-reasoner" || !models[0].Caps.Reasoning {
			t.Fatalf("unexpected models: %+v", models)
		}
	})
}

func TestListModelsReadsWhatTheListSaysAboutEachModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"object":"list","data":[
			{"id":"anthropic/claude-sonnet-5.5","object":"model","context_length":1000000,
			 "supported_parameters":["max_tokens","reasoning","tools"],
			 "architecture":{"input_modalities":["text","image","file"]}},
			{"id":"meta/llama-tiny","object":"model","context_length":8192,
			 "supported_parameters":["max_tokens"],"architecture":{"input_modalities":["text"]}},
			{"id":"deepseek-flash","object":"model"}
		]}`)
	}))
	defer srv.Close()
	a, err := openaichat.New(domain.ProviderConfig{ID: "or", Kind: domain.ProviderOpenRouter, BaseURL: srv.URL}, "k")
	if err != nil {
		t.Fatal(err)
	}
	models, err := a.ListModels(context.Background())
	if err != nil {
		t.Fatalf("list models: %v", err)
	}
	byID := map[string]domain.ModelInfo{}
	for _, m := range models {
		byID[m.Ref.Model] = m
	}

	sonnet := byID["anthropic/claude-sonnet-5.5"]
	if !sonnet.Caps.Reasoning || !sonnet.Caps.Tools || !sonnet.Caps.Vision || !sonnet.Caps.PDF || sonnet.ContextWindow != 1000000 {
		t.Fatalf("a listed thinking model should be read from its listing: %+v", sonnet)
	}
	tiny := byID["meta/llama-tiny"]
	if tiny.Caps.Reasoning || tiny.Caps.Tools || tiny.Caps.Vision || tiny.ContextWindow != 8192 {
		t.Fatalf("a model listed without reasoning, tools or images has none: %+v", tiny)
	}
	if flash := byID["deepseek-flash"]; flash.Caps.Reasoning || flash.ContextWindow != 128000 {
		t.Fatalf("a model listed by id alone falls back to its name: %+v", flash)
	}
}

func TestStepAsksAgainWithoutReasoningEffortWhenTheServerRefusesIt(t *testing.T) {
	sseData, err := os.ReadFile(fixturePath(t, "plain-text", "response.sse"))
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if strings.Contains(string(b), "reasoning_effort") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"Unknown parameter: reasoning_effort","type":"invalid_request_error"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write(sseData)
	}))
	defer srv.Close()
	a, err := openaichat.New(domain.ProviderConfig{ID: "ds", Kind: domain.ProviderDeepSeek, BaseURL: srv.URL}, "k")
	if err != nil {
		t.Fatal(err)
	}
	req := provider.StepRequest{
		Model:   "deepseek-flash",
		History: []domain.Message{{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}}},
		Options: provider.ModelOptions{ReasoningEffort: "high"},
	}
	var chunks []stream.Chunk
	res, err := a.Step(context.Background(), req, func(c stream.Chunk) error {
		chunks = append(chunks, c)
		return nil
	})
	if err != nil {
		t.Fatalf("step should succeed on the second try: %v", err)
	}
	if len(bodies) != 2 || strings.Contains(bodies[1], "reasoning_effort") {
		t.Fatalf("want one retry without reasoning_effort, got %d requests: %q", len(bodies), bodies)
	}
	if res.Finish != provider.FinishStop || len(chunks) == 0 {
		t.Fatalf("unexpected result %+v with %d chunks", res, len(chunks))
	}

	// Without an effort to drop, a refusal is just an error.
	bodies = nil
	req.Options.ReasoningEffort = ""
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodies = append(bodies, "x")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"bad","type":"invalid_request_error"}}`)
	})
	if _, err := a.Step(context.Background(), req, func(stream.Chunk) error { return nil }); err == nil || len(bodies) != 1 {
		t.Fatalf("want one failed request, got err=%v after %d", err, len(bodies))
	}
}

func TestStepTakesInlineThinkingOutOfTheReply(t *testing.T) {
	var sse strings.Builder
	for _, content := range []string{"<think>\nPlan", " the page.</thi", "nk>\n\nHere", " it is."} {
		b, _ := json.Marshal(content)
		sse.WriteString(`data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"qwen3","choices":[{"index":0,"delta":{"content":` + string(b) + `},"finish_reason":null}]}` + "\n\n")
	}
	sse.WriteString(`data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"qwen3","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse.String())
	}))
	defer srv.Close()
	a, err := openaichat.New(domain.ProviderConfig{ID: "q", Kind: domain.ProviderOpenAICompatible, BaseURL: srv.URL}, "k")
	if err != nil {
		t.Fatal(err)
	}
	req := provider.StepRequest{
		Model:   "qwen3",
		History: []domain.Message{{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}}},
	}
	asm := stream.NewAssembler(nil)
	var kinds []string
	if _, err := a.Step(context.Background(), req, func(c stream.Chunk) error {
		kinds = append(kinds, c.ChunkType())
		return asm.Apply(c)
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"reasoning-start", "reasoning-delta", "reasoning-delta", "reasoning-end", "text-start", "text-delta", "text-delta", "text-end"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("chunks: got %v, want %v", kinds, want)
	}
	parts := asm.Parts()
	if len(parts) != 2 {
		t.Fatalf("want a thought and a reply, got %#v", parts)
	}
	if r, ok := parts[0].(domain.ReasoningPart); !ok || r.Text != "Plan the page." {
		t.Fatalf("thought: %#v", parts[0])
	}
	if r, ok := parts[1].(domain.TextPart); !ok || r.Text != "Here it is." {
		t.Fatalf("reply: %#v", parts[1])
	}
}

func TestStepSaysWhyTheServerRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = io.WriteString(w, `{"error":{"message":"This request requires more credits, or fewer max_tokens.","code":402}}`)
	}))
	defer srv.Close()
	a, err := openaichat.New(domain.ProviderConfig{ID: "or", Kind: domain.ProviderOpenRouter, BaseURL: srv.URL}, "k")
	if err != nil {
		t.Fatal(err)
	}
	req := provider.StepRequest{
		Model:   "x-ai/grok-4.7",
		History: []domain.Message{{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Hi"}}}},
	}
	_, err = a.Step(context.Background(), req, func(stream.Chunk) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "402") || !strings.Contains(err.Error(), "requires more credits") {
		t.Fatalf("the error should carry the server's reason, got %v", err)
	}
}
