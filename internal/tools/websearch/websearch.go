package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

type Backend string

const (
	BackendTavily Backend = "tavily"
	BackendExa    Backend = "exa"
	BackendBrave  Backend = "brave"

	defaultMaxResults = 5
	maxAllowedResults = 10
	maxResponseBytes  = 2 * 1024 * 1024

	defaultTavilyURL = "https://api.tavily.com/search"
	defaultExaURL    = "https://api.exa.ai/search"
	defaultBraveURL  = "https://api.search.brave.com/res/v1/web/search"
)

type Config struct {
	Backend    Backend
	APIKey     string
	KeyFunc    func() (string, error)
	BaseURL    string
	HTTPClient *http.Client
}

type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

type Tool struct {
	cfg Config
}

func New(cfg Config) (*Tool, error) {
	switch cfg.Backend {
	case BackendTavily, BackendExa, BackendBrave:
	default:
		return nil, fmt.Errorf("websearch: unsupported backend %q", cfg.Backend)
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Tool{cfg: cfg}, nil
}

func (t *Tool) Spec() tools.Spec {
	return tools.Spec{
		Name:        tools.NameWebSearch,
		Description: "Search the web for up-to-date information and return matching titles, URLs, and snippets.",
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "query": {
      "type": "string",
      "description": "Search query"
    },
    "maxResults": {
      "type": "integer",
      "minimum": 1,
      "maximum": 10,
      "default": 5
    }
  },
  "required": ["query"],
  "additionalProperties": false
}`),
	}
}

func (t *Tool) Call(ctx context.Context, input json.RawMessage, emit func(stream.Chunk) error) (json.RawMessage, error) {
	var args struct {
		Query      string `json:"query"`
		MaxResults int    `json:"maxResults"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("websearch: invalid input: %w", err)
	}
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return nil, errors.New("websearch: query is required")
	}
	maxResults := args.MaxResults
	if maxResults <= 0 {
		maxResults = defaultMaxResults
	}
	if maxResults > maxAllowedResults {
		maxResults = maxAllowedResults
	}

	apiKey, err := t.resolveKey()
	if err != nil {
		return nil, err
	}

	var results []Result
	switch t.cfg.Backend {
	case BackendTavily:
		results, err = t.searchTavily(ctx, apiKey, query, maxResults)
	case BackendExa:
		results, err = t.searchExa(ctx, apiKey, query, maxResults)
	case BackendBrave:
		results, err = t.searchBrave(ctx, apiKey, query, maxResults)
	default:
		return nil, fmt.Errorf("websearch: unsupported backend %q", t.cfg.Backend)
	}
	if err != nil {
		return nil, err
	}

	if emit != nil {
		for _, r := range results {
			if r.URL == "" {
				continue
			}
			chunk := stream.SourceURLChunk{
				SourceID: "search-" + uuid.NewString(),
				URL:      r.URL,
				Title:    r.Title,
			}
			if err := emit(chunk); err != nil {
				return nil, fmt.Errorf("websearch: emit source chunk: %w", err)
			}
		}
	}

	raw, err := json.Marshal(struct {
		Query   string   `json:"query"`
		Results []Result `json:"results"`
	}{
		Query:   query,
		Results: results,
	})
	if err != nil {
		return nil, err
	}
	out, _ := tools.TruncateOutput(raw, tools.MaxOutputBytes)
	return out, nil
}

func (t *Tool) resolveKey() (string, error) {
	if t.cfg.KeyFunc != nil {
		k, err := t.cfg.KeyFunc()
		if err != nil {
			return "", fmt.Errorf("websearch: load api key: %w", err)
		}
		if strings.TrimSpace(k) == "" {
			return "", errors.New("websearch: empty api key")
		}
		return k, nil
	}
	if strings.TrimSpace(t.cfg.APIKey) == "" {
		return "", errors.New("websearch: api key is required")
	}
	return t.cfg.APIKey, nil
}

func (t *Tool) searchTavily(ctx context.Context, apiKey, query string, maxResults int) ([]Result, error) {
	endpoint := t.cfg.BaseURL
	if endpoint == "" {
		endpoint = defaultTavilyURL
	}
	body, err := json.Marshal(struct {
		APIKey     string `json:"api_key"`
		Query      string `json:"query"`
		MaxResults int    `json:"max_results"`
	}{
		APIKey:     apiKey,
		Query:      query,
		MaxResults: maxResults,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	data, err := t.doRequest(req)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("websearch: decode tavily response: %w", err)
	}

	out := make([]Result, 0, len(resp.Results))
	for _, item := range resp.Results {
		out = append(out, Result{
			Title:   item.Title,
			URL:     item.URL,
			Snippet: item.Content,
		})
	}
	return out, nil
}

func (t *Tool) searchExa(ctx context.Context, apiKey, query string, maxResults int) ([]Result, error) {
	endpoint := t.cfg.BaseURL
	if endpoint == "" {
		endpoint = defaultExaURL
	}
	body, err := json.Marshal(map[string]any{
		"query":      query,
		"numResults": maxResults,
		"contents": map[string]any{
			"text": map[string]any{
				"maxCharacters": 1000,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)

	data, err := t.doRequest(req)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Results []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
			Text  string `json:"text"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("websearch: decode exa response: %w", err)
	}

	out := make([]Result, 0, len(resp.Results))
	for _, item := range resp.Results {
		out = append(out, Result{
			Title:   item.Title,
			URL:     item.URL,
			Snippet: item.Text,
		})
	}
	return out, nil
}

func (t *Tool) searchBrave(ctx context.Context, apiKey, query string, maxResults int) ([]Result, error) {
	endpoint := t.cfg.BaseURL
	if endpoint == "" {
		endpoint = defaultBraveURL
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("websearch: parse brave url: %w", err)
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("count", strconv.Itoa(maxResults))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", apiKey)

	data, err := t.doRequest(req)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("websearch: decode brave response: %w", err)
	}

	out := make([]Result, 0, len(resp.Web.Results))
	for _, item := range resp.Web.Results {
		out = append(out, Result{
			Title:   item.Title,
			URL:     item.URL,
			Snippet: item.Description,
		})
	}
	return out, nil
}

func (t *Tool) doRequest(req *http.Request) ([]byte, error) {
	resp, err := t.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("websearch: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("websearch: read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("websearch: backend %s returned HTTP %d", t.cfg.Backend, resp.StatusCode)
	}
	return body, nil
}
