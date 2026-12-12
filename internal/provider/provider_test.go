package provider_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func TestRegistryAllP0Kinds(t *testing.T) {
	reg := provider.NewRegistry()

	cases := []struct {
		kind        domain.ProviderKind
		baseURL     string
		apiKey      string
		wantDefault string
	}{
		{domain.ProviderAnthropic, "", "sk-ant", ""},
		{domain.ProviderOpenAI, "", "sk-oai", ""},
		{domain.ProviderGoogle, "", "gem-key", ""},
		{domain.ProviderDeepSeek, "", "sk-ds", "https://api.deepseek.com/v1"},
		{domain.ProviderOpenRouter, "", "sk-or", "https://openrouter.ai/api/v1"},
		{domain.ProviderOllama, "", "", "http://localhost:11434/v1"},
		{domain.ProviderOpenAICompatible, "https://llm.example.com/v1", "sk-c", ""},
	}

	for _, tc := range cases {
		if !reg.Supports(tc.kind) {
			t.Errorf("registry missing P0 kind %q", tc.kind)
		}
		if got := provider.DefaultBaseURL(tc.kind); got != tc.wantDefault {
			t.Errorf("DefaultBaseURL(%q) = %q, want %q", tc.kind, got, tc.wantDefault)
		}
		cfg := domain.ProviderConfig{
			ID:      domain.ProviderID("prov-" + string(tc.kind)),
			Kind:    tc.kind,
			Name:    string(tc.kind),
			BaseURL: tc.baseURL,
		}
		a, err := reg.New(cfg, tc.apiKey)
		if err != nil {
			t.Errorf("reg.New(%q) failed: %v", tc.kind, err)
		}
		if a == nil {
			t.Errorf("reg.New(%q) returned nil adapter", tc.kind)
		}
		a2, err := provider.New(cfg, tc.apiKey)
		if err != nil || a2 == nil {
			t.Errorf("provider.New(%q) = (%v, %v)", tc.kind, a2, err)
		}
	}

	if _, err := provider.New(domain.ProviderConfig{
		ID:   "bad-compat",
		Kind: domain.ProviderOpenAICompatible,
	}, "k"); err == nil {
		t.Error("expected error for openai-compatible without baseURL")
	}

	if _, err := provider.New(domain.ProviderConfig{
		ID:   "bad-kind",
		Kind: "unknown-provider",
	}, "k"); err == nil {
		t.Error("expected error for unknown provider kind")
	}
}

func TestFormatArtifactReference(t *testing.T) {
	got := provider.FormatArtifactReference(domain.ArtifactPart{
		ArtifactID: "art_42",
		Version:    3,
		Title:      "Snake Game",
		Kind:       domain.ArtifactHTML,
	})
	want := "Artifact Snake Game (art_42, version 3)"
	if got != want {
		t.Fatalf("FormatArtifactReference = %q, want %q", got, want)
	}
}

func TestCrossProviderHistoryIgnoresForeignMetadata(t *testing.T) {
	mixedHistory := []domain.Message{
		{
			Role: domain.RoleUser,
			Parts: []domain.Part{
				domain.TextPart{Text: "Build a widget."},
			},
		},
		{
			Role: domain.RoleAssistant,
			Parts: []domain.Part{
				domain.ReasoningPart{
					ID:   "r_ant",
					Text: "Anthropic thought",
					ProviderMetadata: domain.Metadata{
						"anthropic": {"signature": "ant_sig_secret"},
					},
				},
				domain.ReasoningPart{
					ID:   "r_ant_redacted",
					Text: "",
					ProviderMetadata: domain.Metadata{
						"anthropic": {"redactedData": "ant_redacted_secret"},
					},
				},
				domain.ReasoningPart{
					ID:   "rs_oai",
					Text: "OpenAI summary",
					ProviderMetadata: domain.Metadata{
						"openai": {"itemId": "rs_oai", "encryptedContent": "oai_enc_secret"},
					},
				},
				domain.ReasoningPart{
					ID:   "r_gem",
					Text: "Gemini thought",
					ProviderMetadata: domain.Metadata{
						"google": {"thoughtSignature": "Z2VtaW5pLXNlY3JldA=="},
					},
				},
				domain.TextPart{Text: "Created the widget."},
				domain.ArtifactPart{
					ArtifactID: "art_1",
					Version:    2,
					Title:      "Counter Widget",
					Kind:       domain.ArtifactHTML,
				},
			},
		},
		{
			Role: domain.RoleUser,
			Parts: []domain.Part{
				domain.TextPart{Text: "Add dark mode."},
			},
		},
	}

	targets := []struct {
		name         string
		kind         domain.ProviderKind
		model        string
		fixture      string
		mustContain  []string
		mustNotMatch []string
	}{
		{
			name:         "anthropic",
			kind:         domain.ProviderAnthropic,
			model:        "claude-sonnet-4-5-20250929",
			fixture:      filepath.Join("..", "..", "testdata", "fixtures", "anthropic", "plain-text", "response.sse"),
			mustContain:  []string{"ant_sig_secret", "ant_redacted_secret", "Artifact Counter Widget (art_1, version 2)"},
			mustNotMatch: []string{"oai_enc_secret", "Z2VtaW5pLXNlY3JldA=="},
		},
		{
			name:         "openairesponses",
			kind:         domain.ProviderOpenAI,
			model:        "gpt-4.1",
			fixture:      filepath.Join("..", "..", "testdata", "fixtures", "openairesponses", "plain-text", "response.sse"),
			mustContain:  []string{"oai_enc_secret", "Artifact Counter Widget (art_1, version 2)"},
			mustNotMatch: []string{"ant_sig_secret", "ant_redacted_secret", "Z2VtaW5pLXNlY3JldA=="},
		},
		{
			name:         "openaichat",
			kind:         domain.ProviderDeepSeek,
			model:        "deepseek-chat",
			fixture:      filepath.Join("..", "..", "testdata", "fixtures", "openaichat", "plain-text", "response.sse"),
			mustContain:  []string{"Artifact Counter Widget (art_1, version 2)"},
			mustNotMatch: []string{"ant_sig_secret", "ant_redacted_secret", "oai_enc_secret", "Z2VtaW5pLXNlY3JldA=="},
		},
		{
			name:         "gemini",
			kind:         domain.ProviderGoogle,
			model:        "gemini-2.5-pro",
			fixture:      filepath.Join("..", "..", "testdata", "fixtures", "gemini", "plain-text", "response.sse"),
			mustContain:  []string{"Z2VtaW5pLXNlY3JldA==", "Artifact Counter Widget (art_1, version 2)"},
			mustNotMatch: []string{"ant_sig_secret", "ant_redacted_secret", "oai_enc_secret"},
		},
	}

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			sseBytes, err := os.ReadFile(tc.fixture)
			if err != nil {
				t.Fatal(err)
			}
			var reqBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reqBody, _ = io.ReadAll(r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write(sseBytes)
			}))
			defer srv.Close()

			a, err := provider.New(domain.ProviderConfig{
				ID:      domain.ProviderID("p-" + tc.name),
				Kind:    tc.kind,
				BaseURL: srv.URL,
			}, "test-key")
			if err != nil {
				t.Fatal(err)
			}

			asm := stream.NewAssembler(nil)
			_, err = a.Step(context.Background(), provider.StepRequest{
				Model:   tc.model,
				History: mixedHistory,
			}, func(c stream.Chunk) error {
				return asm.Apply(c)
			})
			if err != nil {
				t.Fatalf("Step(%s) failed: %v", tc.name, err)
			}

			raw := string(reqBody)
			for _, want := range tc.mustContain {
				if !strings.Contains(raw, want) {
					t.Errorf("%s request missing expected %q:\n%s", tc.name, want, raw)
				}
			}
			for _, forbidden := range tc.mustNotMatch {
				if strings.Contains(raw, forbidden) {
					t.Errorf("%s request leaked foreign metadata %q:\n%s", tc.name, forbidden, raw)
				}
			}
		})
	}
}
