package store_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/store"
	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "chatbot.sqlite")
	s, err := store.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("Open(%q): %v", dbPath, err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return s, dbPath
}

func TestOpenWALAndMigrationsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "nested", "chatbot.sqlite")

	s1, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}

	s2, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("second Open (idempotent migrations): %v", err)
	}
	defer s2.Close()

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer rawDB.Close()

	var journalMode string
	if err := rawDB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	wantTables := []string{
		"conversations",
		"messages",
		"messages_fts",
		"artifacts",
		"artifact_versions",
		"providers",
		"models",
		"mcp_servers",
		"tool_policies",
		"skill_states",
		"settings",
	}
	for _, table := range wantTables {
		var name string
		err := rawDB.QueryRowContext(
			ctx,
			`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`,
			table,
		).Scan(&name)
		if err != nil {
			t.Errorf("expected table %q to exist: %v", table, err)
		}
	}
}

func TestRecoverStreamingMessages(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	convID := domain.NewConversationID()
	if _, err := s.CreateConversation(ctx, domain.Conversation{ID: convID, Title: "Crash test"}); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}

	statuses := []domain.MessageStatus{
		domain.StatusStreaming,
		domain.StatusStreaming,
		domain.StatusComplete,
		domain.StatusAwaitingApproval,
		domain.StatusError,
		domain.StatusAborted,
	}
	ids := make([]domain.MessageID, len(statuses))
	for i, st := range statuses {
		id := domain.NewMessageID()
		ids[i] = id
		_, err := s.InsertMessage(ctx, domain.Message{
			ID:             id,
			ConversationID: convID,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: fmt.Sprintf("partial-%d", i)}},
			Status:         st,
		})
		if err != nil {
			t.Fatalf("InsertMessage[%d]: %v", i, err)
		}
	}

	n, err := s.RecoverStreamingMessages(ctx)
	if err != nil {
		t.Fatalf("RecoverStreamingMessages: %v", err)
	}
	if n != 2 {
		t.Fatalf("recovered = %d, want 2", n)
	}

	n2, err := s.RecoverStreamingMessages(ctx)
	if err != nil {
		t.Fatalf("second RecoverStreamingMessages: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("second recovered = %d, want 0", n2)
	}

	want := []domain.MessageStatus{
		domain.StatusAborted,
		domain.StatusAborted,
		domain.StatusComplete,
		domain.StatusAwaitingApproval,
		domain.StatusError,
		domain.StatusAborted,
	}
	for i, id := range ids {
		got, err := s.GetMessage(ctx, id)
		if err != nil {
			t.Fatalf("GetMessage[%d]: %v", i, err)
		}
		if got.Status != want[i] {
			t.Errorf("msg[%d].Status = %q, want %q", i, got.Status, want[i])
		}
		if len(got.Parts) != 1 {
			t.Errorf("msg[%d] lost parts during recovery", i)
		}
	}
}

func TestConversationCRUDAndPagination(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	baseTime := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	var convIDs []domain.ConversationID
	for i := 0; i < 5; i++ {
		id := domain.NewConversationID()
		convIDs = append(convIDs, id)
		created, err := s.CreateConversation(ctx, domain.Conversation{
			ID:           id,
			Title:        fmt.Sprintf("Conv %d", i),
			SystemPrompt: "initial",
			CreatedAt:    baseTime.Add(time.Duration(i) * time.Minute),
			UpdatedAt:    baseTime.Add(time.Duration(i) * time.Minute),
		})
		if err != nil {
			t.Fatalf("CreateConversation[%d]: %v", i, err)
		}
		if !created {
			t.Fatalf("CreateConversation[%d] created = false, want true", i)
		}
	}

	createdAgain, err := s.CreateConversation(ctx, domain.Conversation{
		ID:    convIDs[0],
		Title: "Should not overwrite",
	})
	if err != nil {
		t.Fatalf("idempotent CreateConversation: %v", err)
	}
	if createdAgain {
		t.Fatal("duplicate CreateConversation returned created = true, want false")
	}

	got0, err := s.GetConversation(ctx, convIDs[0])
	if err != nil {
		t.Fatalf("GetConversation: %v", err)
	}
	if got0.Title != "Conv 0" {
		t.Fatalf("Title = %q, want %q", got0.Title, "Conv 0")
	}

	page1, cursor1, err := s.ListConversations(ctx, "", 2)
	if err != nil {
		t.Fatalf("ListConversations page 1: %v", err)
	}
	if len(page1) != 2 || cursor1 == "" {
		t.Fatalf("page1 len=%d cursor=%q, want len=2 non-empty cursor", len(page1), cursor1)
	}
	if page1[0].ID != convIDs[4] || page1[1].ID != convIDs[3] {
		t.Fatalf("page1 order = [%s, %s], want [%s, %s]", page1[0].ID, page1[1].ID, convIDs[4], convIDs[3])
	}

	page2, cursor2, err := s.ListConversations(ctx, cursor1, 2)
	if err != nil {
		t.Fatalf("ListConversations page 2: %v", err)
	}
	if len(page2) != 2 || cursor2 == "" {
		t.Fatalf("page2 len=%d cursor=%q, want len=2 non-empty cursor", len(page2), cursor2)
	}
	if page2[0].ID != convIDs[2] || page2[1].ID != convIDs[1] {
		t.Fatalf("page2 order = [%s, %s], want [%s, %s]", page2[0].ID, page2[1].ID, convIDs[2], convIDs[1])
	}

	page3, cursor3, err := s.ListConversations(ctx, cursor2, 2)
	if err != nil {
		t.Fatalf("ListConversations page 3: %v", err)
	}
	if len(page3) != 1 || cursor3 != "" || page3[0].ID != convIDs[0] {
		t.Fatalf("page3 = len %d cursor %q, want 1 item (%s) and empty cursor", len(page3), cursor3, convIDs[0])
	}

	if _, _, err := s.ListConversations(ctx, "bad-cursor", 2); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("invalid cursor err = %v, want ErrInvalidInput", err)
	}

	if err := s.RenameConversation(ctx, convIDs[0], "Renamed"); err != nil {
		t.Fatalf("RenameConversation: %v", err)
	}
	if err := s.UpdateConversationSystemPrompt(ctx, convIDs[0], "be concise"); err != nil {
		t.Fatalf("UpdateConversationSystemPrompt: %v", err)
	}
	wantModel := &domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-5"}
	if err := s.UpdateConversationModel(ctx, convIDs[0], wantModel); err != nil {
		t.Fatalf("UpdateConversationModel: %v", err)
	}

	updated, err := s.GetConversation(ctx, convIDs[0])
	if err != nil {
		t.Fatalf("GetConversation after updates: %v", err)
	}
	if updated.Title != "Renamed" || updated.SystemPrompt != "be concise" {
		t.Fatalf("unexpected updated conversation: %+v", updated)
	}
	gotModel, err := s.GetConversationModel(ctx, convIDs[0])
	if err != nil {
		t.Fatalf("GetConversationModel: %v", err)
	}
	if !reflect.DeepEqual(gotModel, wantModel) {
		t.Fatalf("GetConversationModel = %+v, want %+v", gotModel, wantModel)
	}

	if err := s.UpdateConversationModel(ctx, convIDs[0], nil); err != nil {
		t.Fatalf("clear conversation model: %v", err)
	}
	clearedModel, err := s.GetConversationModel(ctx, convIDs[0])
	if err != nil || clearedModel != nil {
		t.Fatalf("cleared model = (%+v, %v), want (nil, nil)", clearedModel, err)
	}

	msgID := domain.NewMessageID()
	if _, err := s.InsertMessage(ctx, domain.Message{
		ID:             msgID,
		ConversationID: convIDs[0],
		Role:           domain.RoleUser,
		Parts:          []domain.Part{domain.TextPart{Text: "cascade deletion needle"}},
		Status:         domain.StatusComplete,
	}); err != nil {
		t.Fatalf("InsertMessage: %v", err)
	}
	artID := domain.ArtifactID("art-cascade")
	if _, err := s.CreateArtifact(ctx, domain.Artifact{
		ID:             artID,
		ConversationID: convIDs[0],
		Kind:           domain.ArtifactHTML,
		Title:          "Demo",
	}, domain.ArtifactVersion{
		MessageID: msgID,
		Content:   "<h1>hi</h1>",
	}); err != nil {
		t.Fatalf("CreateArtifact: %v", err)
	}

	if err := s.DeleteConversation(ctx, convIDs[0]); err != nil {
		t.Fatalf("DeleteConversation: %v", err)
	}
	if err := s.DeleteConversation(ctx, convIDs[0]); err != nil {
		t.Fatalf("idempotent DeleteConversation: %v", err)
	}
	if _, err := s.GetConversation(ctx, convIDs[0]); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetConversation after delete err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetMessage(ctx, msgID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetMessage after cascade err = %v, want ErrNotFound", err)
	}
	if _, _, err := s.GetArtifact(ctx, artID, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetArtifact after cascade err = %v, want ErrNotFound", err)
	}
	hits, err := s.SearchConversations(ctx, "cascade deletion needle")
	if err != nil {
		t.Fatalf("SearchConversations after delete: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("expected 0 FTS hits after delete, got %+v", hits)
	}
}

func TestMessageTreeThreeWayBranchingAndSwitching(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	convID := domain.NewConversationID()
	otherConvID := domain.NewConversationID()
	if _, err := s.CreateConversation(ctx, domain.Conversation{ID: convID, Title: "Branches"}); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}
	if _, err := s.CreateConversation(ctx, domain.Conversation{ID: otherConvID, Title: "Other"}); err != nil {
		t.Fatalf("CreateConversation other: %v", err)
	}

	t0 := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	u1 := domain.NewMessageID()
	a1 := domain.NewMessageID()
	a2 := domain.NewMessageID()
	a3 := domain.NewMessageID()
	u2 := domain.NewMessageID()
	a2b := domain.NewMessageID()
	otherMsg := domain.NewMessageID()

	msgs := []domain.Message{
		{
			ID:             u1,
			ConversationID: convID,
			Role:           domain.RoleUser,
			Parts:          []domain.Part{domain.TextPart{Text: "Write a haiku"}},
			Status:         domain.StatusComplete,
			CreatedAt:      t0,
		},
		{
			ID:             a1,
			ConversationID: convID,
			ParentID:       &u1,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "Branch one"}},
			Model:          &domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-5"},
			Status:         domain.StatusComplete,
			CreatedAt:      t0.Add(1 * time.Second),
		},
		{
			ID:             a2,
			ConversationID: convID,
			ParentID:       &u1,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "Branch two"}},
			Model:          &domain.ModelRef{Provider: "openai", Model: "gpt-5"},
			Status:         domain.StatusComplete,
			CreatedAt:      t0.Add(2 * time.Second),
		},
		{
			ID:             a3,
			ConversationID: convID,
			ParentID:       &u1,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "Branch three"}},
			Model:          &domain.ModelRef{Provider: "google", Model: "gemini-2.5-pro"},
			Status:         domain.StatusComplete,
			CreatedAt:      t0.Add(3 * time.Second),
		},
		{
			ID:             u2,
			ConversationID: convID,
			ParentID:       &a2,
			Role:           domain.RoleUser,
			Parts:          []domain.Part{domain.TextPart{Text: "Follow up on branch two"}},
			Status:         domain.StatusComplete,
			CreatedAt:      t0.Add(4 * time.Second),
		},
		{
			ID:             a2b,
			ConversationID: convID,
			ParentID:       &u2,
			Role:           domain.RoleAssistant,
			Parts:          []domain.Part{domain.TextPart{Text: "Streaming draft"}},
			Status:         domain.StatusStreaming,
			CreatedAt:      t0.Add(5 * time.Second),
		},
		{
			ID:             otherMsg,
			ConversationID: otherConvID,
			Role:           domain.RoleUser,
			Parts:          []domain.Part{domain.TextPart{Text: "Unrelated"}},
			Status:         domain.StatusComplete,
			CreatedAt:      t0,
		},
	}

	for _, m := range msgs {
		created, err := s.InsertMessage(ctx, m)
		if err != nil {
			t.Fatalf("InsertMessage(%s): %v", m.ID, err)
		}
		if !created {
			t.Fatalf("InsertMessage(%s) created = false, want true", m.ID)
		}
	}

	createdAgain, err := s.InsertMessage(ctx, msgs[0])
	if err != nil || createdAgain {
		t.Fatalf("duplicate InsertMessage = (%v, %v), want (false, nil)", createdAgain, err)
	}

	roots, err := s.ListChildren(ctx, convID, nil)
	if err != nil {
		t.Fatalf("ListChildren(nil): %v", err)
	}
	if len(roots) != 1 || roots[0].ID != u1 {
		t.Fatalf("roots = %+v, want [%s]", roots, u1)
	}

	siblings, err := s.ListChildren(ctx, convID, &u1)
	if err != nil {
		t.Fatalf("ListChildren(u1): %v", err)
	}
	if len(siblings) != 3 || siblings[0].ID != a1 || siblings[1].ID != a2 || siblings[2].ID != a3 {
		t.Fatalf("siblings = %d items, want [a1, a2, a3]", len(siblings))
	}

	branch2, err := s.GetBranch(ctx, convID, a2b)
	if err != nil {
		t.Fatalf("GetBranch(a2b): %v", err)
	}
	wantIDs := []domain.MessageID{u1, a2, u2, a2b}
	if len(branch2) != len(wantIDs) {
		t.Fatalf("branch2 len = %d, want %d", len(branch2), len(wantIDs))
	}
	for i, wid := range wantIDs {
		if branch2[i].ID != wid {
			t.Fatalf("branch2[%d].ID = %s, want %s", i, branch2[i].ID, wid)
		}
	}

	for _, leaf := range []domain.MessageID{a1, a2b, a3} {
		if err := s.SwitchBranch(ctx, convID, leaf); err != nil {
			t.Fatalf("SwitchBranch(%s): %v", leaf, err)
		}
		conv, err := s.GetConversation(ctx, convID)
		if err != nil {
			t.Fatalf("GetConversation: %v", err)
		}
		if conv.ActiveLeafID == nil || *conv.ActiveLeafID != leaf {
			t.Fatalf("ActiveLeafID = %v, want %s", conv.ActiveLeafID, leaf)
		}
	}

	if err := s.SwitchBranch(ctx, convID, otherMsg); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SwitchBranch(otherConv msg) err = %v, want ErrNotFound", err)
	}
	if _, err := s.GetBranch(ctx, convID, otherMsg); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetBranch(otherConv msg) err = %v, want ErrNotFound", err)
	}
	if _, err := s.InsertMessage(ctx, domain.Message{
		ID:             domain.NewMessageID(),
		ConversationID: convID,
		ParentID:       &otherMsg,
		Role:           domain.RoleUser,
		Status:         domain.StatusComplete,
	}); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("cross-conversation parent err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.InsertMessage(ctx, domain.Message{
		ID:             domain.NewMessageID(),
		ConversationID: domain.NewConversationID(),
		Role:           domain.RoleUser,
		Status:         domain.StatusComplete,
	}); err == nil {
		t.Fatal("expected FK failure inserting message for nonexistent conversation")
	}

	approved := true
	updatedMsg := domain.Message{
		ID: a2b,
		Parts: []domain.Part{
			domain.ReasoningPart{Text: "thinking...", ProviderMetadata: domain.Metadata{"anthropic": {"signature": "sig123"}}},
			domain.ToolPart{
				ToolName:   "web_search",
				ToolCallID: "call-1",
				State:      domain.ToolOutputAvailable,
				Input:      json.RawMessage(`{"query":"haiku"}`),
				Output:     json.RawMessage(`{"results":[]}`),
				Approval:   &domain.Approval{ID: "app-1", Approved: &approved},
			},
			domain.SourceURLPart{SourceID: "src-1", URL: "https://example.com", Title: "Example"},
			domain.TextPart{Text: "Final polished reply"},
		},
		Model:      &domain.ModelRef{Provider: "openai", Model: "gpt-5"},
		Usage:      &domain.Usage{InputTokens: 120, OutputTokens: 45},
		Status:     domain.StatusComplete,
		ErrorText:  "",
		DurationMs: 145_000,
	}
	if err := s.UpdateMessage(ctx, updatedMsg); err != nil {
		t.Fatalf("UpdateMessage: %v", err)
	}

	fetched, err := s.GetMessage(ctx, a2b)
	if err != nil {
		t.Fatalf("GetMessage(a2b): %v", err)
	}
	if fetched.Status != domain.StatusComplete {
		t.Fatalf("Status = %q, want complete", fetched.Status)
	}
	if fetched.Usage == nil || fetched.Usage.InputTokens != 120 || fetched.Usage.OutputTokens != 45 {
		t.Fatalf("Usage = %+v, want {120, 45}", fetched.Usage)
	}
	if fetched.DurationMs != 145_000 {
		t.Fatalf("DurationMs = %d, want 145000", fetched.DurationMs)
	}
	branch, err := s.GetBranch(ctx, fetched.ConversationID, a2b)
	if err != nil {
		t.Fatalf("GetBranch(a2b): %v", err)
	}
	if got := branch[len(branch)-1].DurationMs; got != 145_000 {
		t.Fatalf("branch leaf DurationMs = %d, want 145000", got)
	}
	if len(fetched.Parts) != 4 {
		t.Fatalf("len(Parts) = %d, want 4", len(fetched.Parts))
	}
	tp, ok := fetched.Parts[3].(domain.TextPart)
	if !ok || tp.Text != "Final polished reply" {
		t.Fatalf("Parts[3] = %#v, want TextPart(Final polished reply)", fetched.Parts[3])
	}
}

func TestSearchConversationsFTS5(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	conv1 := domain.NewConversationID()
	conv2 := domain.NewConversationID()
	_, _ = s.CreateConversation(ctx, domain.Conversation{ID: conv1, Title: "SQLite Internals"})
	_, _ = s.CreateConversation(ctx, domain.Conversation{ID: conv2, Title: "Seatbelt Sandbox"})

	m1 := domain.NewMessageID()
	m2 := domain.NewMessageID()
	_, err := s.InsertMessage(ctx, domain.Message{
		ID:             m1,
		ConversationID: conv1,
		Role:           domain.RoleAssistant,
		Parts: []domain.Part{
			domain.ReasoningPart{Text: "hidden reasoning token"},
			domain.TextPart{Text: "Write-ahead logging enables concurrent readers in SQLite."},
		},
		Status: domain.StatusComplete,
	})
	if err != nil {
		t.Fatalf("InsertMessage m1: %v", err)
	}
	_, err = s.InsertMessage(ctx, domain.Message{
		ID:             m2,
		ConversationID: conv2,
		Role:           domain.RoleUser,
		Parts:          []domain.Part{domain.TextPart{Text: "How do C++ compilers handle error: 500 flags?"}},
		Status:         domain.StatusComplete,
	})
	if err != nil {
		t.Fatalf("InsertMessage m2: %v", err)
	}

	hits, err := s.SearchConversations(ctx, "concurrent readers")
	if err != nil {
		t.Fatalf("SearchConversations: %v", err)
	}
	if len(hits) != 1 || hits[0].ConversationID != conv1 || hits[0].MessageID != m1 {
		t.Fatalf("hits = %+v, want conv1/m1", hits)
	}
	if !strings.Contains(hits[0].Snippet, "<mark>") {
		t.Fatalf("expected highlighted snippet, got %q", hits[0].Snippet)
	}

	reasoningHits, err := s.SearchConversations(ctx, "hidden reasoning")
	if err != nil {
		t.Fatalf("SearchConversations reasoning: %v", err)
	}
	if len(reasoningHits) != 0 {
		t.Fatalf("reasoning part should not be indexed in text FTS, got %+v", reasoningHits)
	}

	for _, q := range []string{`C++`, `error: 500`, `"unclosed quote`, `   `} {
		if _, err := s.SearchConversations(ctx, q); err != nil {
			t.Fatalf("SearchConversations(%q) failed: %v", q, err)
		}
	}
	punctHits, err := s.SearchConversations(ctx, `error: 500`)
	if err != nil || len(punctHits) != 1 || punctHits[0].ConversationID != conv2 {
		t.Fatalf("SearchConversations('error: 500') = (%+v, %v), want conv2", punctHits, err)
	}

	if err := s.UpdateMessage(ctx, domain.Message{
		ID:     m1,
		Parts:  []domain.Part{domain.TextPart{Text: "Updated content about quantum entanglement."}},
		Status: domain.StatusComplete,
	}); err != nil {
		t.Fatalf("UpdateMessage m1: %v", err)
	}

	oldHits, err := s.SearchConversations(ctx, "concurrent readers")
	if err != nil || len(oldHits) != 0 {
		t.Fatalf("old text still matched after update: (%+v, %v)", oldHits, err)
	}
	newHits, err := s.SearchConversations(ctx, "quantum")
	if err != nil || len(newHits) != 1 || newHits[0].ConversationID != conv1 {
		t.Fatalf("updated text not found: (%+v, %v)", newHits, err)
	}

	if err := s.DeleteConversation(ctx, conv1); err != nil {
		t.Fatalf("DeleteConversation: %v", err)
	}
	deletedHits, err := s.SearchConversations(ctx, "quantum")
	if err != nil || len(deletedHits) != 0 {
		t.Fatalf("deleted conversation still matched FTS: (%+v, %v)", deletedHits, err)
	}
}

func TestArtifactsVersioning(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	convID := domain.NewConversationID()
	msg1 := domain.NewMessageID()
	msg2 := domain.NewMessageID()
	_, _ = s.CreateConversation(ctx, domain.Conversation{ID: convID, Title: "Artifacts"})
	_, _ = s.InsertMessage(ctx, domain.Message{
		ID: msg1, ConversationID: convID, Role: domain.RoleAssistant, Status: domain.StatusComplete,
	})
	_, _ = s.InsertMessage(ctx, domain.Message{
		ID: msg2, ConversationID: convID, ParentID: &msg1, Role: domain.RoleAssistant, Status: domain.StatusComplete,
	})

	art := domain.Artifact{
		ID:             "snake-game",
		ConversationID: convID,
		Kind:           domain.ArtifactReact,
		Title:          "Snake Game",
	}
	v1, err := s.CreateArtifact(ctx, art, domain.ArtifactVersion{
		MessageID: msg1,
		Content:   "export default function App() { return <div>v1</div> }",
	})
	if err != nil {
		t.Fatalf("CreateArtifact: %v", err)
	}
	if v1.Version != 1 || v1.ArtifactID != art.ID {
		t.Fatalf("v1 = %+v, want version 1", v1)
	}

	const concurrentAdds = 5
	var wg sync.WaitGroup
	errs := make(chan error, concurrentAdds)
	for i := 0; i < concurrentAdds; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, addErr := s.AddArtifactVersion(ctx, domain.ArtifactVersion{
				ArtifactID: art.ID,
				MessageID:  msg2,
				Content:    fmt.Sprintf("version content %d", idx),
			})
			if addErr != nil {
				errs <- addErr
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent AddArtifactVersion: %v", err)
	}

	versions, err := s.ListArtifactVersions(ctx, art.ID)
	if err != nil {
		t.Fatalf("ListArtifactVersions: %v", err)
	}
	if len(versions) != 1+concurrentAdds {
		t.Fatalf("len(versions) = %d, want %d", len(versions), 1+concurrentAdds)
	}
	for i, v := range versions {
		if v.Version != i+1 {
			t.Fatalf("versions[%d].Version = %d, want %d", i, v.Version, i+1)
		}
	}

	gotArt, latest, err := s.GetArtifact(ctx, art.ID, 0)
	if err != nil {
		t.Fatalf("GetArtifact latest: %v", err)
	}
	if gotArt.Title != art.Title || latest.Version != 1+concurrentAdds {
		t.Fatalf("GetArtifact(0) = (%+v, v%d), want v%d", gotArt, latest.Version, 1+concurrentAdds)
	}

	_, gotV1, err := s.GetArtifact(ctx, art.ID, 1)
	if err != nil || gotV1.Content != v1.Content {
		t.Fatalf("GetArtifact(1) = (%+v, %v), want v1 content", gotV1, err)
	}
	if _, _, err := s.GetArtifact(ctx, art.ID, 999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetArtifact(999) err = %v, want ErrNotFound", err)
	}

	convArts, err := s.ListConversationArtifacts(ctx, convID)
	if err != nil || len(convArts) != 1 || convArts[0].ID != art.ID {
		t.Fatalf("ListConversationArtifacts = (%+v, %v), want [snake-game]", convArts, err)
	}
}

func TestProvidersModelsMCPPoliciesSkillsAndSettings(t *testing.T) {
	ctx := context.Background()
	s, dbPath := openTestStore(t)

	p1 := domain.ProviderConfig{
		ID:      "anthropic",
		Kind:    domain.ProviderAnthropic,
		Name:    "Anthropic",
		BaseURL: "https://api.anthropic.com",
		Headers: map[string]string{"X-Test": "1"},
	}
	p2 := domain.ProviderConfig{
		ID:   "openai",
		Kind: domain.ProviderOpenAI,
		Name: "OpenAI",
	}
	if err := s.SaveProvider(ctx, p1); err != nil {
		t.Fatalf("SaveProvider p1: %v", err)
	}
	if err := s.SaveProvider(ctx, p2); err != nil {
		t.Fatalf("SaveProvider p2: %v", err)
	}

	gotP1, err := s.GetProvider(ctx, "anthropic")
	if err != nil || !reflect.DeepEqual(gotP1, p1) {
		t.Fatalf("GetProvider = (%+v, %v), want %+v", gotP1, err, p1)
	}
	providers, err := s.ListProviders(ctx)
	if err != nil || len(providers) != 2 {
		t.Fatalf("ListProviders = (%d, %v), want 2", len(providers), err)
	}

	if err := s.UpsertModels(ctx, "anthropic", []domain.ModelInfo{
		{
			Ref:           domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-5"},
			DisplayName:   "Claude Sonnet 4.5",
			ContextWindow: 200000,
			Caps:          domain.ModelCaps{Vision: true, PDF: true, Reasoning: true, Tools: true, NativeWebSearch: true},
			Enabled:       true,
		},
	}); err != nil {
		t.Fatalf("UpsertModels anthropic: %v", err)
	}
	if err := s.UpsertModels(ctx, "openai", []domain.ModelInfo{
		{
			Ref:           domain.ModelRef{Provider: "openai", Model: "gpt-5"},
			DisplayName:   "GPT-5",
			ContextWindow: 256000,
			Caps:          domain.ModelCaps{Vision: true, Reasoning: true, Tools: true},
			Enabled:       true,
		},
	}); err != nil {
		t.Fatalf("UpsertModels openai: %v", err)
	}

	allModels, err := s.ListModels(ctx, "")
	if err != nil || len(allModels) != 2 {
		t.Fatalf("ListModels('') = (%d, %v), want 2", len(allModels), err)
	}
	if err := s.SetModelEnabled(ctx, domain.ModelRef{Provider: "openai", Model: "gpt-5"}, false); err != nil {
		t.Fatalf("SetModelEnabled: %v", err)
	}
	openaiModels, err := s.ListModels(ctx, "openai")
	if err != nil || len(openaiModels) != 1 || openaiModels[0].Enabled {
		t.Fatalf("ListModels('openai') = (%+v, %v), want enabled=false", openaiModels, err)
	}
	if err := s.DeleteProvider(ctx, "anthropic"); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	afterCascade, err := s.ListModels(ctx, "anthropic")
	if err != nil || len(afterCascade) != 0 {
		t.Fatalf("models after provider delete = (%+v, %v), want empty", afterCascade, err)
	}

	stdioSrv := domain.MCPServer{
		ID:      "fs",
		Name:    "Filesystem",
		Enabled: true,
		Transport: &domain.StdioTransport{
			Command: "npx",
			Args:    []string{"-y", "@modelcontextprotocol/server-filesystem", "/tmp"},
			Env:     map[string]string{"NODE_ENV": "production"},
		},
	}
	httpSrv := domain.MCPServer{
		ID:      "linear",
		Name:    "Linear",
		Enabled: false,
		Transport: &domain.HTTPTransport{
			URL:  "https://mcp.linear.app/mcp",
			Auth: domain.HTTPAuth{Kind: domain.HTTPAuthOAuth},
		},
	}
	if err := s.SaveMCPServer(ctx, stdioSrv); err != nil {
		t.Fatalf("SaveMCPServer stdio: %v", err)
	}
	if err := s.SaveMCPServer(ctx, httpSrv); err != nil {
		t.Fatalf("SaveMCPServer http: %v", err)
	}
	gotStdio, err := s.GetMCPServer(ctx, "fs")
	if err != nil || !reflect.DeepEqual(gotStdio, stdioSrv) {
		t.Fatalf("GetMCPServer(fs) = (%#v, %v), want %#v", gotStdio, err, stdioSrv)
	}
	srvs, err := s.ListMCPServers(ctx)
	if err != nil || len(srvs) != 2 {
		t.Fatalf("ListMCPServers = (%d, %v), want 2", len(srvs), err)
	}
	if err := s.DeleteMCPServer(ctx, "linear"); err != nil {
		t.Fatalf("DeleteMCPServer: %v", err)
	}
	if _, err := s.GetMCPServer(ctx, "linear"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetMCPServer deleted err = %v, want ErrNotFound", err)
	}

	if err := s.SetToolPolicy(ctx, domain.ToolPolicy{Tool: "run_command", Mode: domain.ApprovalAsk}); err != nil {
		t.Fatalf("SetToolPolicy: %v", err)
	}
	if err := s.SetToolPolicy(ctx, domain.ToolPolicy{Tool: "mcp__fs__read_file", Mode: domain.ApprovalAuto}); err != nil {
		t.Fatalf("SetToolPolicy 2: %v", err)
	}
	pol, err := s.GetToolPolicy(ctx, "mcp__fs__read_file")
	if err != nil || pol.Mode != domain.ApprovalAuto {
		t.Fatalf("GetToolPolicy = (%+v, %v), want auto", pol, err)
	}
	pols, err := s.ListToolPolicies(ctx)
	if err != nil || len(pols) != 2 {
		t.Fatalf("ListToolPolicies = (%d, %v), want 2", len(pols), err)
	}
	if err := s.DeleteToolPolicy(ctx, "run_command"); err != nil {
		t.Fatalf("DeleteToolPolicy: %v", err)
	}

	if err := s.SetSkillState(ctx, "/Users/test/.agents/skills/pdf", true); err != nil {
		t.Fatalf("SetSkillState: %v", err)
	}
	if err := s.SetSkillState(ctx, "/Users/test/.claude/skills/lint", false); err != nil {
		t.Fatalf("SetSkillState 2: %v", err)
	}
	states, err := s.GetSkillStates(ctx)
	if err != nil || !states["/Users/test/.agents/skills/pdf"] || states["/Users/test/.claude/skills/lint"] {
		t.Fatalf("GetSkillStates = (%+v, %v)", states, err)
	}

	defaultSettings, err := s.GetAppSettings(ctx)
	if err != nil {
		t.Fatalf("GetAppSettings default: %v", err)
	}
	if !reflect.DeepEqual(defaultSettings, domain.DefaultAppSettings()) {
		t.Fatalf("default settings = %+v, want %+v", defaultSettings, domain.DefaultAppSettings())
	}

	custom := domain.AppSettings{
		DefaultModel:      &domain.ModelRef{Provider: "openai", Model: "gpt-5"},
		TitleModel:        &domain.ModelRef{Provider: "openai", Model: "gpt-5-mini"},
		MaxSteps:          30,
		SearchBackend:     "tavily",
		RunCommandEnabled: false,
		AllowedReadPaths:  []string{"/opt/tools"},
		LinkedSkillDirs:   []string{"/Users/test/.agents/skills"},
	}
	if err := s.SaveAppSettings(ctx, custom); err != nil {
		t.Fatalf("SaveAppSettings: %v", err)
	}
	loaded, err := s.GetAppSettings(ctx)
	if err != nil || !reflect.DeepEqual(loaded, custom) {
		t.Fatalf("GetAppSettings = (%+v, %v), want %+v", loaded, err, custom)
	}

	if err := s.SetSetting(ctx, "theme", json.RawMessage(`"dark"`)); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	rawTheme, err := s.GetSetting(ctx, "theme")
	if err != nil || string(rawTheme) != `"dark"` {
		t.Fatalf("GetSetting(theme) = (%s, %v)", rawTheme, err)
	}
	if err := s.SetSetting(ctx, "broken", json.RawMessage(`{bad`)); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("SetSetting invalid JSON err = %v, want ErrInvalidInput", err)
	}

	masterKey := make([]byte, 32)
	if _, err := rand.Read(masterKey); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	oversizedToken := bytes.Repeat([]byte("oauth-token-payload-"), 200)
	if err := s.SetEncryptedBlob(ctx, "mcp:oauth:linear", masterKey, oversizedToken); err != nil {
		t.Fatalf("SetEncryptedBlob: %v", err)
	}
	decrypted, err := s.GetEncryptedBlob(ctx, "mcp:oauth:linear", masterKey)
	if err != nil || !bytes.Equal(decrypted, oversizedToken) {
		t.Fatalf("GetEncryptedBlob mismatch: err=%v len=%d", err, len(decrypted))
	}

	wrongKey := make([]byte, 32)
	if _, err := s.GetEncryptedBlob(ctx, "mcp:oauth:linear", wrongKey); err == nil {
		t.Fatal("expected decryption failure with wrong master key")
	}

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open raw: %v", err)
	}
	defer rawDB.Close()
	var storedRaw string
	if err := rawDB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'encrypted:mcp:oauth:linear'`).Scan(&storedRaw); err != nil {
		t.Fatalf("inspect stored blob: %v", err)
	}
	if strings.Contains(storedRaw, "oauth-token-payload") {
		t.Fatal("encrypted blob stored plaintext in sqlite")
	}
	if err := s.DeleteEncryptedBlob(ctx, "mcp:oauth:linear"); err != nil {
		t.Fatalf("DeleteEncryptedBlob: %v", err)
	}
	if _, err := s.GetEncryptedBlob(ctx, "mcp:oauth:linear", masterKey); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetEncryptedBlob after delete err = %v, want ErrNotFound", err)
	}
}

func TestConcurrentReadsAndWrites(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers*2)
	for i := 0; i < workers; i++ {
		wg.Add(2)
		go func(idx int) {
			defer wg.Done()
			cid := domain.NewConversationID()
			if _, err := s.CreateConversation(ctx, domain.Conversation{
				ID:    cid,
				Title: fmt.Sprintf("Worker %d", idx),
			}); err != nil {
				errs <- err
				return
			}
			mid := domain.NewMessageID()
			if _, err := s.InsertMessage(ctx, domain.Message{
				ID:             mid,
				ConversationID: cid,
				Role:           domain.RoleUser,
				Parts:          []domain.Part{domain.TextPart{Text: fmt.Sprintf("concurrent payload %d", idx)}},
				Status:         domain.StatusComplete,
			}); err != nil {
				errs <- err
			}
		}(i)
		go func() {
			defer wg.Done()
			if _, _, err := s.ListConversations(ctx, "", 20); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent store op failed: %v", err)
	}
}

func TestPinnedAndTemporaryConversations(t *testing.T) {
	ctx := context.Background()
	s, _ := openTestStore(t)

	a, b, temp := domain.NewConversationID(), domain.NewConversationID(), domain.NewConversationID()
	for _, c := range []domain.Conversation{{ID: a, Title: "A"}, {ID: b, Title: "B"}, {ID: temp, Title: "T", Temporary: true}} {
		if _, err := s.CreateConversation(ctx, c); err != nil {
			t.Fatal(err)
		}
		if _, err := s.InsertMessage(ctx, domain.Message{
			ID: domain.NewMessageID(), ConversationID: c.ID, Role: domain.RoleUser,
			Parts: []domain.Part{domain.TextPart{Text: "zebra crossing " + c.Title}}, Status: domain.StatusComplete,
		}); err != nil {
			t.Fatal(err)
		}
	}
	model := &domain.ModelRef{Provider: "anthropic", Model: "claude-sonnet-4-6"}
	if err := s.UpdateConversationModel(ctx, a, model); err != nil {
		t.Fatal(err)
	}

	ids := func(cs []domain.Conversation) []domain.ConversationID {
		out := make([]domain.ConversationID, len(cs))
		for i, c := range cs {
			out[i] = c.ID
		}
		return out
	}

	list, _, err := s.ListConversations(ctx, "", 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("history should hide temporary chats: %v %v", ids(list), err)
	}
	if hits, _ := s.SearchConversations(ctx, "zebra"); len(hits) != 2 {
		t.Fatalf("search should hide temporary chats: %+v", hits)
	}
	got, err := s.GetConversation(ctx, a)
	if err != nil || got.Model == nil || *got.Model != *model || got.PinnedAt != nil {
		t.Fatalf("conversation a = %+v, %v", got, err)
	}

	before := got.UpdatedAt
	if err := s.SetConversationPinned(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := s.SetConversationPinned(ctx, b, true); err != nil {
		t.Fatal(err)
	}
	pinned, err := s.ListPinnedConversations(ctx)
	if err != nil || len(pinned) != 2 || pinned[0].ID != b || pinned[1].ID != a || pinned[0].PinnedAt == nil {
		t.Fatalf("pinned = %v, %v", ids(pinned), err)
	}
	if list, _, _ := s.ListConversations(ctx, "", 10); len(list) != 0 {
		t.Fatalf("pinned chats should leave the history: %v", ids(list))
	}
	if err := s.SetConversationPinned(ctx, a, false); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetConversation(ctx, a)
	if got.PinnedAt != nil || !got.UpdatedAt.Equal(before) {
		t.Fatalf("unpin should clear pinned_at and keep updated_at: %+v", got)
	}
	if err := s.SetConversationPinned(ctx, domain.NewConversationID(), true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("pin missing err = %v", err)
	}

	removed, err := s.DeleteTemporaryConversations(ctx)
	if err != nil || len(removed) != 1 || removed[0] != temp {
		t.Fatalf("DeleteTemporaryConversations = %v, %v", removed, err)
	}
	if _, err := s.GetConversation(ctx, temp); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("temporary chat should be gone: %v", err)
	}
	if again, err := s.DeleteTemporaryConversations(ctx); err != nil || len(again) != 0 {
		t.Fatalf("second purge = %v, %v", again, err)
	}
}
