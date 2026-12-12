package webfetch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

const (
	defaultTimeout      = 30 * time.Second
	defaultMaxBodyBytes = 2 * 1024 * 1024
)

type Config struct {
	HTTPClient     *http.Client
	Timeout        time.Duration
	MaxBodyBytes   int64
	MaxOutputBytes int
}

type Tool struct {
	client         *http.Client
	timeout        time.Duration
	maxBodyBytes   int64
	maxOutputBytes int
}

func New(cfg Config) *Tool {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultMaxBodyBytes
	}
	maxOut := cfg.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = tools.MaxOutputBytes
	}
	return &Tool{
		client:         client,
		timeout:        timeout,
		maxBodyBytes:   maxBody,
		maxOutputBytes: maxOut,
	}
}

func (t *Tool) Spec() tools.Spec {
	return tools.Spec{
		Name:        tools.NameWebFetch,
		Description: "Fetch the contents of an HTTP or HTTPS URL and extract readable text.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "url": {
      "type": "string",
      "description": "HTTP or HTTPS URL to fetch"
    }
  },
  "required": ["url"],
  "additionalProperties": false
}`),
	}
}

func (t *Tool) Call(ctx context.Context, input json.RawMessage, _ func(stream.Chunk) error) (json.RawMessage, error) {
	var args struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("webfetch: invalid input: %w", err)
	}
	rawURL := strings.TrimSpace(args.URL)
	parsedURL, err := url.Parse(rawURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return nil, fmt.Errorf("webfetch: invalid http(s) url %q", rawURL)
	}

	reqCtx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("webfetch: build request: %w", err)
	}
	req.Header.Set("User-Agent", "ai-chatbot/1.0")
	req.Header.Set("Accept", "text/html, text/plain, application/json;q=0.9, */*;q=0.5")

	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("webfetch: fetch url: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("webfetch: HTTP %d from %s", resp.StatusCode, parsedURL.Host)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, t.maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("webfetch: read body: %w", err)
	}
	bodyCapped := int64(len(bodyBytes)) > t.maxBodyBytes
	if bodyCapped {
		bodyBytes = bodyBytes[:t.maxBodyBytes]
	}

	contentType := resp.Header.Get("Content-Type")
	var title, text string
	if isHTMLContent(contentType, bodyBytes) {
		title, text = extractHTMLText(bodyBytes)
	} else {
		text = string(bodyBytes)
	}

	text, outTruncated := tools.TruncateString(text, t.maxOutputBytes)
	truncated := bodyCapped || outTruncated

	finalURL := parsedURL.String()
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return json.Marshal(struct {
		URL         string `json:"url"`
		Title       string `json:"title,omitempty"`
		ContentType string `json:"contentType,omitempty"`
		Content     string `json:"content"`
		Truncated   bool   `json:"truncated,omitempty"`
	}{
		URL:         finalURL,
		Title:       title,
		ContentType: contentType,
		Content:     text,
		Truncated:   truncated,
	})
}

func isHTMLContent(contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml") {
		return true
	}
	if ct != "" {
		return false
	}
	trimmed := bytes.TrimSpace(body)
	return bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<!doctype html")) ||
		bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<html"))
}

func extractHTMLText(raw []byte) (title, text string) {
	z := html.NewTokenizer(bytes.NewReader(raw))
	var out strings.Builder
	var titleBuf strings.Builder
	skipDepth := 0
	inTitle := false

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if isSkippedTag(tag) {
				skipDepth++
				continue
			}
			if tag == "title" {
				inTitle = true
				continue
			}
			if skipDepth == 0 && isBlockTag(tag) {
				out.WriteByte('\n')
			}
		case html.SelfClosingTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if skipDepth == 0 && (tag == "br" || tag == "hr") {
				out.WriteByte('\n')
			}
		case html.EndTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if isSkippedTag(tag) && skipDepth > 0 {
				skipDepth--
				continue
			}
			if tag == "title" {
				inTitle = false
				continue
			}
			if skipDepth == 0 && isBlockTag(tag) {
				out.WriteByte('\n')
			}
		case html.TextToken:
			chunk := string(z.Text())
			if inTitle {
				titleBuf.WriteString(chunk)
				continue
			}
			if skipDepth > 0 {
				continue
			}
			out.WriteString(chunk)
		}
	}

	return strings.TrimSpace(collapseSpaces(titleBuf.String())), normalizeLines(out.String())
}

func isSkippedTag(tag string) bool {
	switch tag {
	case "script", "style", "noscript", "svg", "template":
		return true
	default:
		return false
	}
}

func isBlockTag(tag string) bool {
	switch tag {
	case "p", "div", "br", "hr", "li", "ul", "ol", "tr", "table",
		"h1", "h2", "h3", "h4", "h5", "h6",
		"section", "article", "header", "footer", "main", "nav", "blockquote", "pre":
		return true
	default:
		return false
	}
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func normalizeLines(s string) string {
	lines := strings.Split(s, "\n")
	var cleaned []string
	blankRun := 0
	for _, line := range lines {
		c := collapseSpaces(line)
		if c == "" {
			if len(cleaned) > 0 && blankRun == 0 {
				cleaned = append(cleaned, "")
				blankRun = 1
			}
			continue
		}
		blankRun = 0
		cleaned = append(cleaned, c)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}
