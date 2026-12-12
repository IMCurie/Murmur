package websearch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools/websearch"
)

func TestWebSearchBackendsAndSourceChunkEmission(t *testing.T) {
	t.Run("tavily", func(t *testing.T) {
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("expected POST, got %s", r.Method)
			}
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"title":"Go Docs","url":"https://go.dev","content":"Go language"}]}`))
		}))
		defer srv.Close()

		tool, err := websearch.New(websearch.Config{
			Backend:    websearch.BackendTavily,
			APIKey:     "tvly-test",
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		var chunks []stream.Chunk
		out, err := tool.Call(context.Background(), json.RawMessage(`{"query":"golang","maxResults":3}`), func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Call: %v", err)
		}

		if gotBody["api_key"] != "tvly-test" || gotBody["query"] != "golang" {
			t.Fatalf("unexpected request body: %v", gotBody)
		}
		if len(chunks) != 1 {
			t.Fatalf("expected 1 source-url chunk, got %d", len(chunks))
		}
		src, ok := chunks[0].(stream.SourceURLChunk)
		if !ok || src.URL != "https://go.dev" || src.Title != "Go Docs" || src.SourceID == "" {
			t.Fatalf("unexpected chunk: %#v", chunks[0])
		}

		var parsed struct {
			Results []websearch.Result `json:"results"`
		}
		if err := json.Unmarshal(out, &parsed); err != nil {
			t.Fatalf("unmarshal output: %v", err)
		}
		if len(parsed.Results) != 1 || parsed.Results[0].Snippet != "Go language" {
			t.Fatalf("unexpected results: %+v", parsed.Results)
		}
	})

	t.Run("exa", func(t *testing.T) {
		var gotKey string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotKey = r.Header.Get("x-api-key")
			_, _ = w.Write([]byte(`{"results":[{"title":"Exa Result","url":"https://exa.ai","text":"Neural search"}]}`))
		}))
		defer srv.Close()

		tool, err := websearch.New(websearch.Config{
			Backend:    websearch.BackendExa,
			APIKey:     "exa-secret",
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		var chunks []stream.Chunk
		out, err := tool.Call(context.Background(), json.RawMessage(`{"query":"neural search"}`), func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if gotKey != "exa-secret" {
			t.Fatalf("got header key %q, want exa-secret", gotKey)
		}
		if len(chunks) != 1 {
			t.Fatalf("expected 1 source chunk, got %d", len(chunks))
		}
		var parsed struct {
			Results []websearch.Result `json:"results"`
		}
		if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Results) != 1 || parsed.Results[0].URL != "https://exa.ai" {
			t.Fatalf("unexpected exa output: %s err=%v", out, err)
		}
	})

	t.Run("brave", func(t *testing.T) {
		var gotToken, gotQuery, gotCount string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotToken = r.Header.Get("X-Subscription-Token")
			gotQuery = r.URL.Query().Get("q")
			gotCount = r.URL.Query().Get("count")
			_, _ = w.Write([]byte(`{"web":{"results":[{"title":"Brave Hit 1","url":"https://one.test","description":"Desc 1"},{"title":"Brave Hit 2","url":"https://two.test","description":"Desc 2"}]}}`))
		}))
		defer srv.Close()

		tool, err := websearch.New(websearch.Config{
			Backend:    websearch.BackendBrave,
			KeyFunc:    func() (string, error) { return "brave-tok", nil },
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}

		var chunks []stream.Chunk
		_, err = tool.Call(context.Background(), json.RawMessage(`{"query":"macOS seatbelt","maxResults":2}`), func(c stream.Chunk) error {
			chunks = append(chunks, c)
			return nil
		})
		if err != nil {
			t.Fatalf("Call: %v", err)
		}
		if gotToken != "brave-tok" || gotQuery != "macOS seatbelt" || gotCount != "2" {
			t.Fatalf("unexpected brave request: token=%q q=%q count=%q", gotToken, gotQuery, gotCount)
		}
		if len(chunks) != 2 {
			t.Fatalf("expected 2 source-url chunks, got %d", len(chunks))
		}
	})
}
