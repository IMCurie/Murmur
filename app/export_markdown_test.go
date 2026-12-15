package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/egoist/mygo"
)

func TestRenderMarkdown(t *testing.T) {
	sonnet := domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-6"}
	conv := domain.Conversation{Title: "Trip plan", SystemPrompt: "Be brief.\nUse metric."}
	branch := []domain.Message{
		{Role: domain.RoleUser, Parts: []domain.Part{
			domain.FilePart{MediaType: "image/png", Filename: "map.png"},
			domain.TextPart{Text: "Plan a day in Kyoto"},
		}},
		{Role: domain.RoleAssistant, Model: &sonnet, Parts: []domain.Part{
			domain.ReasoningPart{Text: "Consider temples."},
			domain.ToolPart{ToolName: "web_search", State: domain.ToolOutputAvailable},
			domain.ToolPart{ToolName: "fetch", State: domain.ToolOutputError},
			domain.TextPart{Text: "Start at **Fushimi Inari**."},
			domain.SourceURLPart{URL: "https://example.com/a", Title: "Guide [2026]"},
			domain.ArtifactPart{Title: "Itinerary", Version: 2},
		}},
		{Role: domain.RoleAssistant, ErrorText: "rate limited"},
	}
	got := renderMarkdown(conv, branch, func(r domain.ModelRef) string { return "Claude Sonnet 4.6" }, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))

	for _, want := range []string{
		"# Trip plan\n",
		"> **Instructions:** Be brief.\n> Use metric.",
		"## You\n\n📎 map.png\n\nPlan a day in Kyoto",
		"## Claude Sonnet 4.6",
		"<details>\n<summary>Thinking</summary>\n\nConsider temples.\n\n</details>",
		"> Used `web_search`",
		"> Used `fetch` (failed)",
		"Start at **Fushimi Inari**.",
		"> Artifact: **Itinerary** (version 2)",
		`- [Guide \[2026\]](https://example.com/a)`,
		"## Assistant\n\n> ⚠️ rate limited",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestExportFilename(t *testing.T) {
	cases := map[string]string{
		"":                       "Chat.md",
		"  Q3 plan: draft/v2?  ": "Q3 plan- draft-v2-.md",
		"...":                    "Chat.md",
		strings.Repeat("é", 100): strings.Repeat("é", 80) + ".md",
	}
	for in, want := range cases {
		if got := exportFilename(in); got != want {
			t.Errorf("exportFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConversationServicePinAndExport(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out.md")
	var offered string
	rt, capture := newTestRuntime(t, func(o *RuntimeOptions) {
		o.SaveFile = func(_ *mygo.Window, name string) (string, error) {
			offered = name
			return dest, nil
		}
	})
	ctx := context.Background()

	convID := domain.NewConversationID()
	if _, err := rt.store.CreateConversation(ctx, domain.Conversation{ID: convID, Title: "Kyoto: day one"}); err != nil {
		t.Fatal(err)
	}
	msgID := domain.NewMessageID()
	if _, err := rt.store.InsertMessage(ctx, domain.Message{
		ID: msgID, ConversationID: convID, Role: domain.RoleUser,
		Parts: []domain.Part{domain.TextPart{Text: "Plan a day"}}, Status: domain.StatusComplete,
	}); err != nil {
		t.Fatal(err)
	}
	if err := rt.store.UpdateActiveLeaf(ctx, convID, &msgID); err != nil {
		t.Fatal(err)
	}

	before := len(capture.snapshotConversations())
	if err := rt.Conversation.SetPinned(ctx, string(convID), true); err != nil {
		t.Fatal(err)
	}
	if len(capture.snapshotConversations()) <= before {
		t.Fatalf("pinning should broadcast a change")
	}
	pinned, err := rt.Conversation.ListPinned(ctx)
	if err != nil || len(pinned) != 1 || pinned[0].ID != convID {
		t.Fatalf("ListPinned = %+v, %v", pinned, err)
	}
	if page, _ := rt.Conversation.List(ctx, "", 10); len(page.Items) != 0 {
		t.Fatalf("pinned chat also listed in history: %+v", page.Items)
	}

	path, err := rt.Conversation.ExportMarkdown(ctx, string(convID))
	if err != nil || path != dest {
		t.Fatalf("ExportMarkdown = %q, %v", path, err)
	}
	if offered != "Kyoto- day one.md" {
		t.Fatalf("offered name %q", offered)
	}
	raw, err := os.ReadFile(dest)
	if err != nil || !strings.Contains(string(raw), "# Kyoto: day one") || !strings.Contains(string(raw), "## You\n\nPlan a day") {
		t.Fatalf("export = %q, %v", raw, err)
	}

	// Canceling the save dialog writes nothing and isn't an error.
	rt.saveFile = func(*mygo.Window, string) (string, error) { return "", nil }
	if path, err := rt.Conversation.ExportMarkdown(ctx, string(convID)); err != nil || path != "" {
		t.Fatalf("canceled export = %q, %v", path, err)
	}
}
