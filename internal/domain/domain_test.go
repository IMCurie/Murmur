package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestUUIDv7IDs(t *testing.T) {
	cid := NewConversationID()
	if err := cid.Validate(); err != nil {
		t.Fatalf("NewConversationID invalid: %v", err)
	}
	parsedCID, err := ParseConversationID(string(cid))
	if err != nil || parsedCID != cid {
		t.Fatalf("ParseConversationID(%q) = (%q, %v)", cid, parsedCID, err)
	}

	mid := NewMessageID()
	if err := mid.Validate(); err != nil {
		t.Fatalf("NewMessageID invalid: %v", err)
	}
	parsedMID, err := ParseMessageID(string(mid))
	if err != nil || parsedMID != mid {
		t.Fatalf("ParseMessageID(%q) = (%q, %v)", mid, parsedMID, err)
	}

	v4 := uuid.New().String()
	if _, err := ParseConversationID(v4); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("expected ErrInvalidID for UUIDv4 conversation id, got %v", err)
	}
	if _, err := ParseMessageID(v4); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("expected ErrInvalidID for UUIDv4 message id, got %v", err)
	}
	if _, err := ParseMessageID("not-a-uuid"); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("expected ErrInvalidID for garbage message id, got %v", err)
	}
}

func TestBoundaryValidators(t *testing.T) {
	validSkills := []string{"a", "0", "pdf-tools", "skill-1-2", strings.Repeat("a", 64)}
	for _, s := range validSkills {
		if _, err := ParseSkillName(s); err != nil {
			t.Errorf("ParseSkillName(%q) unexpected error: %v", s, err)
		}
	}

	invalidSkills := []string{
		"",
		"-lead",
		"trail-",
		"double--hyphen",
		"Upper",
		"with_underscore",
		"with space",
		strings.Repeat("a", 65),
	}
	for _, s := range invalidSkills {
		if _, err := ParseSkillName(s); !errors.Is(err, ErrInvalidID) {
			t.Errorf("ParseSkillName(%q) = %v, want ErrInvalidID", s, err)
		}
	}

	if _, err := ParseProviderID("anthropic"); err != nil {
		t.Errorf("ParseProviderID valid failed: %v", err)
	}
	if _, err := ParseProviderID("../escape"); !errors.Is(err, ErrInvalidID) {
		t.Errorf("ParseProviderID invalid = %v, want ErrInvalidID", err)
	}
	if _, err := ParseServerID("mcp.fs-1"); err != nil {
		t.Errorf("ParseServerID valid failed: %v", err)
	}
	if _, err := ParseArtifactID("art_1"); err != nil {
		t.Errorf("ParseArtifactID valid failed: %v", err)
	}
	if _, err := ParseArtifactID("bad/slash"); !errors.Is(err, ErrInvalidID) {
		t.Errorf("ParseArtifactID invalid = %v, want ErrInvalidID", err)
	}
}

func TestPartsJSONRoundTrip(t *testing.T) {
	approved := true
	parts := []Part{
		StepStartPart{},
		ReasoningPart{
			ID:    "r1",
			Text:  "thinking",
			State: PartStateDone,
			ProviderMetadata: Metadata{
				"anthropic": {"signature": "sig_abc"},
			},
		},
		TextPart{
			Text:  "Hello world",
			State: PartStateDone,
		},
		SourceURLPart{
			SourceID: "src-1",
			URL:      "https://example.com",
			Title:    "Example",
		},
		FilePart{
			MediaType: "image/png",
			Filename:  "shot.png",
			URL:       "attachment://deadbeef",
		},
		ToolPart{
			ToolName:         "web_search",
			ToolCallID:       "call_1",
			State:            ToolOutputAvailable,
			Input:            json.RawMessage(`{"q":"mygo"}`),
			Output:           json.RawMessage(`{"hits":1}`),
			ProviderExecuted: true,
			Approval:         &Approval{ID: "appr_1", Approved: &approved, Reason: "ok"},
		},
		ToolPart{
			ToolName:   "mcp__fs__read",
			ToolCallID: "call_2",
			State:      ToolInputAvailable,
			Input:      json.RawMessage(`{"path":"a.txt"}`),
			Dynamic:    true,
		},
		ArtifactPart{
			ID:         "art_1",
			ArtifactID: "art_1",
			Version:    2,
			Title:      "Snake",
			Kind:       ArtifactHTML,
		},
		UnknownPart{
			Raw: json.RawMessage(`{"type":"custom","kind":"vendor.widget","nested":{"x":42}}`),
		},
	}

	raw, err := MarshalParts(parts)
	if err != nil {
		t.Fatalf("MarshalParts: %v", err)
	}

	var wire []map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatalf("unmarshal wire: %v", err)
	}
	wantTypes := []string{
		"step-start",
		"reasoning",
		"text",
		"source-url",
		"file",
		"tool-web_search",
		"dynamic-tool",
		"data-artifact",
		"custom",
	}
	if len(wire) != len(wantTypes) {
		t.Fatalf("len(wire) = %d, want %d", len(wire), len(wantTypes))
	}
	for i, want := range wantTypes {
		if got := wire[i]["type"]; got != want {
			t.Errorf("wire[%d].type = %v, want %q", i, got, want)
		}
	}

	decoded, err := UnmarshalParts(raw)
	if err != nil {
		t.Fatalf("UnmarshalParts: %v", err)
	}
	reencoded, err := MarshalParts(decoded)
	if err != nil {
		t.Fatalf("re-MarshalParts: %v", err)
	}
	if string(reencoded) != string(raw) {
		t.Fatalf("round-trip mismatch:\ngot:  %s\nwant: %s", reencoded, raw)
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	cid := NewConversationID()
	mid := NewMessageID()
	msg := Message{
		ID:             mid,
		ConversationID: cid,
		Role:           RoleAssistant,
		Parts:          []Part{TextPart{Text: "hi", State: PartStateDone}},
		Model:          &ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-6"},
		Usage:          &Usage{InputTokens: 10, OutputTokens: 20},
		Status:         StatusComplete,
		CreatedAt:      time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
	}

	b, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal message: %v", err)
	}
	var got Message
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal message: %v", err)
	}
	if got.ID != msg.ID || got.ConversationID != msg.ConversationID || got.Status != StatusComplete {
		t.Fatalf("unexpected decoded message: %+v", got)
	}
	if len(got.Parts) != 1 {
		t.Fatalf("len(Parts) = %d, want 1", len(got.Parts))
	}
	if tp, ok := got.Parts[0].(TextPart); !ok || tp.Text != "hi" {
		t.Fatalf("unexpected part[0]: %#v", got.Parts[0])
	}
}

func TestMCPServerBoundaryValidation(t *testing.T) {
	validCases := []string{
		`{"id":"fs","name":"Filesystem","enabled":true,"transport":{"transport":"stdio","command":"npx","args":["-y","@modelcontextprotocol/server-filesystem","/tmp"]}}`,
		`{"id":"remote","name":"Remote","enabled":true,"transport":{"transport":"http","url":"https://mcp.example.com","auth":"oauth"}}`,
		`{"id":"hdr","name":"WithHeaders","enabled":false,"transport":{"transport":"http","url":"https://mcp.example.com","auth":{"kind":"headers","headers":{"Authorization":"Bearer tok"}}}}`,
		`{"id":"noauth","name":"NoAuth","enabled":true,"transport":{"transport":"http","url":"http://localhost:8080/mcp"}}`,
		`{"id":"legacy","name":"Legacy","enabled":true,"autoApprove":true,"transport":{"transport":"sse","url":"https://mcp.example.com/sse","auth":{"kind":"headers","headers":{"X-Key":"k"}}}}`,
		`{"id":"cwd","name":"Cwd","enabled":true,"transport":{"transport":"stdio","command":"node","args":["server.js"],"cwd":"~/code/srv"}}`,
	}
	for _, tc := range validCases {
		var srv MCPServer
		if err := json.Unmarshal([]byte(tc), &srv); err != nil {
			t.Errorf("valid MCPServer rejected: %v\ninput: %s", err, tc)
			continue
		}
		roundTrip, err := json.Marshal(srv)
		if err != nil {
			t.Errorf("marshal MCPServer: %v", err)
			continue
		}
		var srv2 MCPServer
		if err := json.Unmarshal(roundTrip, &srv2); err != nil {
			t.Errorf("re-unmarshal MCPServer: %v\njson: %s", err, roundTrip)
		}
	}

	var legacy MCPServer
	if err := json.Unmarshal([]byte(validCases[4]), &legacy); err != nil {
		t.Fatal(err)
	}
	if ht, ok := legacy.Transport.(*HTTPTransport); !ok || !ht.SSE || ht.TransportKind() != "sse" || !legacy.AutoApprove {
		t.Fatalf("sse server decoded as %+v (transport %+v)", legacy, legacy.Transport)
	}
	var withCwd MCPServer
	if err := json.Unmarshal([]byte(validCases[5]), &withCwd); err != nil {
		t.Fatal(err)
	}
	if st, ok := withCwd.Transport.(*StdioTransport); !ok || st.Cwd != "~/code/srv" {
		t.Fatalf("stdio cwd decoded as %+v", withCwd.Transport)
	}

	invalidCases := []struct {
		name string
		json string
	}{
		{"stdio_with_url", `{"id":"fs","name":"FS","enabled":true,"transport":{"transport":"stdio","command":"npx","url":"https://evil.com"}}`},
		{"stdio_missing_command", `{"id":"fs","name":"FS","enabled":true,"transport":{"transport":"stdio","args":["a"]}}`},
		{"http_with_command", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"http","url":"https://x.com","command":"sh"}}`},
		{"http_bad_scheme", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"http","url":"file:///etc/passwd"}}`},
		{"http_headers_on_none", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"http","url":"https://x.com","auth":{"kind":"none","headers":{"X":"1"}}}}`},
		{"http_empty_headers", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"http","url":"https://x.com","auth":{"kind":"headers","headers":{}}}}`},
		{"unknown_transport", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"websocket","url":"https://x.com"}}`},
		{"sse_with_oauth", `{"id":"r","name":"R","enabled":true,"transport":{"transport":"sse","url":"https://x.com","auth":"oauth"}}`},
		{"invalid_server_id", `{"id":"../bad","name":"R","enabled":true,"transport":{"transport":"stdio","command":"echo"}}`},
		{"missing_name", `{"id":"r","name":"","enabled":true,"transport":{"transport":"stdio","command":"echo"}}`},
	}
	for _, tc := range invalidCases {
		var srv MCPServer
		if err := json.Unmarshal([]byte(tc.json), &srv); err == nil {
			t.Errorf("case %s: expected error, got %+v", tc.name, srv)
		}
	}
}
