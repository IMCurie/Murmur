package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

type providerDefaults struct {
	kind        domain.ProviderKind
	upstreamURL string
	envVars     []string
	model       string
}

var providerTable = map[string]providerDefaults{
	"anthropic": {
		kind:        domain.ProviderAnthropic,
		upstreamURL: "https://api.anthropic.com",
		envVars:     []string{"ANTHROPIC_API_KEY"},
		model:       "claude-sonnet-4-5-20250929",
	},
	"openairesponses": {
		kind:        domain.ProviderOpenAI,
		upstreamURL: "https://api.openai.com/v1",
		envVars:     []string{"OPENAI_API_KEY"},
		model:       "gpt-4.1-mini",
	},
	"openaichat": {
		kind:        domain.ProviderDeepSeek,
		upstreamURL: "https://api.deepseek.com/v1",
		envVars:     []string{"DEEPSEEK_API_KEY", "OPENAI_API_KEY"},
		model:       "deepseek-chat",
	},
	"gemini": {
		kind:        domain.ProviderGoogle,
		upstreamURL: "https://generativelanguage.googleapis.com",
		envVars:     []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"},
		model:       "gemini-2.5-flash",
	},
}

type recordedExchange struct {
	Status      int
	ContentType string
	Body        []byte
}

type fixtureMeta struct {
	Status      int    `json:"status"`
	ContentType string `json:"contentType"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "record: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	providerName := fs.String("provider", "", "provider adapter: anthropic, openairesponses, openaichat, gemini")
	scenario := fs.String("scenario", "plain-text", "scenario: plain-text, reasoning, web-search, tool-call, multi-step-tool, image-input")
	modelFlag := fs.String("model", "", "override default model ID")
	baseURLFlag := fs.String("base-url", "", "override upstream base URL")
	apiKeyFlag := fs.String("api-key", "", "API key (defaults to provider environment variable)")
	outDir := fs.String("out", "testdata/fixtures", "output directory for recorded fixtures")
	if err := fs.Parse(args); err != nil {
		return err
	}

	defaults, ok := providerTable[*providerName]
	if !ok {
		return fmt.Errorf("unsupported provider %q (want anthropic, openairesponses, openaichat, or gemini)", *providerName)
	}

	apiKey := strings.TrimSpace(*apiKeyFlag)
	if apiKey == "" {
		for _, env := range defaults.envVars {
			if v := strings.TrimSpace(os.Getenv(env)); v != "" {
				apiKey = v
				break
			}
		}
	}
	if apiKey == "" {
		return fmt.Errorf("missing API key for %s (set -api-key or %s)", *providerName, strings.Join(defaults.envVars, "/"))
	}

	upstreamStr := strings.TrimSpace(*baseURLFlag)
	if upstreamStr == "" {
		upstreamStr = defaults.upstreamURL
	}
	upstream, err := url.Parse(upstreamStr)
	if err != nil {
		return fmt.Errorf("parse upstream URL %q: %w", upstreamStr, err)
	}

	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		model = defaults.model
	}

	var mu sync.Mutex
	var recorded []recordedExchange

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetURL := joinUpstreamURL(upstream, r.URL)
		outReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		for k, vals := range r.Header {
			for _, v := range vals {
				outReq.Header.Add(k, v)
			}
		}
		outReq.Host = upstream.Host

		resp, err := http.DefaultClient.Do(outReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		for k, vals := range resp.Header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)

		var buf bytes.Buffer
		flusher, canFlush := w.(http.Flusher)
		chunk := make([]byte, 4096)
		for {
			n, readErr := resp.Body.Read(chunk)
			if n > 0 {
				buf.Write(chunk[:n])
				_, _ = w.Write(chunk[:n])
				if canFlush {
					flusher.Flush()
				}
			}
			if errors.Is(readErr, io.EOF) {
				break
			}
			if readErr != nil {
				break
			}
		}

		mu.Lock()
		recorded = append(recorded, recordedExchange{
			Status:      resp.StatusCode,
			ContentType: resp.Header.Get("Content-Type"),
			Body:        buf.Bytes(),
		})
		mu.Unlock()
	}))
	defer proxy.Close()

	cfg := domain.ProviderConfig{
		ID:      domain.ProviderID("record-" + *providerName),
		Kind:    defaults.kind,
		Name:    *providerName,
		BaseURL: proxy.URL,
	}
	adapter, err := provider.New(cfg, apiKey)
	if err != nil {
		return err
	}

	req, err := buildScenarioRequest(*scenario, model)
	if err != nil {
		return err
	}

	ctx := context.Background()
	asm := stream.NewAssembler(nil)
	var rawChunks []json.RawMessage
	emit := func(c stream.Chunk) error {
		b, err := stream.MarshalChunk(c)
		if err != nil {
			return err
		}
		rawChunks = append(rawChunks, b)
		return asm.Apply(c)
	}

	res, err := adapter.Step(ctx, req, emit)
	if err != nil {
		return fmt.Errorf("step 1: %w", err)
	}

	if *scenario == "multi-step-tool" && res.Finish == provider.FinishToolCalls {
		for _, p := range asm.Parts() {
			tp, ok := p.(domain.ToolPart)
			if !ok || tp.ProviderExecuted || tp.State != domain.ToolInputAvailable {
				continue
			}
			if err := emit(stream.ToolOutputAvailableChunk{
				ToolCallID: tp.ToolCallID,
				Output:     json.RawMessage(`{"tempC":18,"condition":"sunny"}`),
			}); err != nil {
				return err
			}
		}
		req.History = append(req.History, domain.Message{
			Role:  domain.RoleAssistant,
			Parts: asm.Parts(),
		})
		if _, err := adapter.Step(ctx, req, emit); err != nil {
			return fmt.Errorf("step 2: %w", err)
		}
	}

	targetDir := filepath.Join(*outDir, *providerName, *scenario)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}

	mu.Lock()
	exchanges := append([]recordedExchange(nil), recorded...)
	mu.Unlock()

	for i, ex := range exchanges {
		wireName := "response.sse"
		metaName := "meta.json"
		if len(exchanges) > 1 {
			wireName = fmt.Sprintf("step_%d.sse", i+1)
			metaName = fmt.Sprintf("step_%d.meta.json", i+1)
		}
		if err := os.WriteFile(filepath.Join(targetDir, wireName), ex.Body, 0o644); err != nil {
			return err
		}
		metaBytes, err := json.MarshalIndent(fixtureMeta{
			Status:      ex.Status,
			ContentType: ex.ContentType,
		}, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(targetDir, metaName), metaBytes, 0o644); err != nil {
			return err
		}
	}

	chunksBytes, err := json.MarshalIndent(rawChunks, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(targetDir, "expected_chunks.json"), chunksBytes, 0o644); err != nil {
		return err
	}

	fmt.Printf("Recorded %d exchange(s) to %s\n", len(exchanges), targetDir)
	return nil
}

func joinUpstreamURL(base *url.URL, reqURL *url.URL) string {
	out := *base
	basePath := strings.TrimSuffix(base.Path, "/")
	reqPath := reqURL.Path
	if basePath != "" && strings.HasPrefix(reqPath, basePath) {
		out.Path = reqPath
	} else {
		out.Path = basePath + reqPath
	}
	out.RawQuery = reqURL.RawQuery
	return out.String()
}

func buildScenarioRequest(scenario, model string) (provider.StepRequest, error) {
	req := provider.StepRequest{
		Model:  model,
		System: "You are a concise assistant.",
	}
	switch scenario {
	case "plain-text":
		req.History = []domain.Message{
			{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "Say hello in five words."}}},
		}
	case "reasoning":
		req.Options.ReasoningEffort = "low"
		req.History = []domain.Message{
			{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "What is 17 * 23?"}}},
		}
	case "web-search":
		req.NativeTools = []provider.NativeTool{{Kind: provider.NativeWebSearch}}
		req.History = []domain.Message{
			{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "What is the latest Go release version? Include a source."}}},
		}
	case "tool-call", "multi-step-tool":
		req.Tools = []provider.ToolSpec{
			{
				Name:        "get_weather",
				Description: "Get current weather for a city",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`),
			},
		}
		req.History = []domain.Message{
			{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: "What is the weather in Tokyo?"}}},
		}
	case "image-input":
		samplePNG, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2d8AAAAASUVORK5CYII=")
		if err != nil {
			return provider.StepRequest{}, err
		}
		req.LoadAttachment = func(u string) (string, []byte, error) {
			return "image/png", samplePNG, nil
		}
		req.History = []domain.Message{
			{
				Role: domain.RoleUser,
				Parts: []domain.Part{
					domain.TextPart{Text: "Describe this image briefly."},
					domain.FilePart{MediaType: "image/png", Filename: "pixel.png", URL: "attachment://sample-png"},
				},
			},
		}
	default:
		return provider.StepRequest{}, fmt.Errorf("unknown scenario %q", scenario)
	}
	return req, nil
}
