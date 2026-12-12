package webfetch_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/tools/webfetch"
)

func TestWebFetchStripsHTMLAndScripts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html>
<head>
  <title>Example   Article</title>
  <style>body { color: red; }</style>
  <script>alert("xss");</script>
</head>
<body>
  <h1>Hello World</h1>
  <p>First &amp; <strong>important</strong> paragraph.</p>
  <script>console.log("hidden")</script>
  <p>Second paragraph.</p>
</body>
</html>`))
	}))
	defer srv.Close()

	tool := webfetch.New(webfetch.Config{HTTPClient: srv.Client()})
	out, err := tool.Call(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`"}`), nil)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	var parsed struct {
		URL       string `json:"url"`
		Title     string `json:"title"`
		Content   string `json:"content"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if parsed.Title != "Example Article" {
		t.Fatalf("got title %q, want Example Article", parsed.Title)
	}
	if strings.Contains(parsed.Content, "alert") || strings.Contains(parsed.Content, "color: red") || strings.Contains(parsed.Content, "hidden") {
		t.Fatalf("script/style leaked into content: %q", parsed.Content)
	}
	if !strings.Contains(parsed.Content, "Hello World") || !strings.Contains(parsed.Content, "First & important paragraph.") || !strings.Contains(parsed.Content, "Second paragraph.") {
		t.Fatalf("expected readable text, got %q", parsed.Content)
	}
	if parsed.Truncated {
		t.Fatal("expected Truncated=false for small page")
	}
}

func TestWebFetchSizeCapTimeoutAndValidation(t *testing.T) {
	largeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("B", 2000)))
	}))
	defer largeSrv.Close()

	tool := webfetch.New(webfetch.Config{
		HTTPClient:     largeSrv.Client(),
		MaxOutputBytes: 256,
	})
	out, err := tool.Call(context.Background(), json.RawMessage(`{"url":"`+largeSrv.URL+`"}`), nil)
	if err != nil {
		t.Fatalf("Call large: %v", err)
	}
	var parsed struct {
		Content   string `json:"content"`
		Truncated bool   `json:"truncated"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !parsed.Truncated || !strings.Contains(parsed.Content, "truncated") {
		t.Fatalf("expected truncated output, got %+v", parsed)
	}

	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slowSrv.Close()

	fastTool := webfetch.New(webfetch.Config{
		HTTPClient: slowSrv.Client(),
		Timeout:    100 * time.Millisecond,
	})
	if _, err := fastTool.Call(context.Background(), json.RawMessage(`{"url":"`+slowSrv.URL+`"}`), nil); err == nil {
		t.Fatal("expected timeout error")
	}

	if _, err := tool.Call(context.Background(), json.RawMessage(`{"url":"file:///etc/passwd"}`), nil); err == nil {
		t.Fatal("expected non-http(s) url to be rejected")
	}
}
