package artifact_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools/artifact"
)

type memoryArtifactStore struct {
	artifacts map[domain.ArtifactID]domain.Artifact
	versions  map[domain.ArtifactID][]domain.ArtifactVersion
}

func newMemoryArtifactStore() *memoryArtifactStore {
	return &memoryArtifactStore{
		artifacts: make(map[domain.ArtifactID]domain.Artifact),
		versions:  make(map[domain.ArtifactID][]domain.ArtifactVersion),
	}
}

func (s *memoryArtifactStore) CreateArtifact(_ context.Context, a domain.Artifact, v domain.ArtifactVersion) error {
	s.artifacts[a.ID] = a
	s.versions[a.ID] = []domain.ArtifactVersion{v}
	return nil
}

func (s *memoryArtifactStore) GetLatestArtifact(_ context.Context, id domain.ArtifactID) (domain.Artifact, domain.ArtifactVersion, error) {
	a, ok := s.artifacts[id]
	if !ok {
		return domain.Artifact{}, domain.ArtifactVersion{}, errors.New("not found")
	}
	vers := s.versions[id]
	return a, vers[len(vers)-1], nil
}

func (s *memoryArtifactStore) CreateArtifactVersion(_ context.Context, v domain.ArtifactVersion) error {
	s.versions[v.ArtifactID] = append(s.versions[v.ArtifactID], v)
	return nil
}

func TestCreateAndUpdateArtifactFullAndPartialEdits(t *testing.T) {
	store := newMemoryArtifactStore()
	convID := domain.NewConversationID()
	msgID := domain.NewMessageID()

	createTool := artifact.NewCreateTool(store, convID, msgID)
	updateTool := artifact.NewUpdateTool(store, convID, msgID)

	var chunks []stream.Chunk
	emit := func(c stream.Chunk) error {
		chunks = append(chunks, c)
		return nil
	}

	createOut, err := createTool.Call(context.Background(), json.RawMessage(`{
		"id": "snake-game",
		"title": "Snake Game",
		"kind": "html",
		"content": "<h1>Snake</h1><p>Score: 0</p>"
	}`), emit)
	if err != nil {
		t.Fatalf("create_artifact: %v", err)
	}
	var created struct {
		ArtifactID domain.ArtifactID   `json:"artifactId"`
		Version    int                 `json:"version"`
		Title      string              `json:"title"`
		Kind       domain.ArtifactKind `json:"kind"`
		Shown      string              `json:"shown"`
	}
	if err := json.Unmarshal(createOut, &created); err != nil {
		t.Fatalf("unmarshal createOut: %v", err)
	}
	if !strings.Contains(created.Shown, "card at this point in your reply") {
		t.Fatalf("create result should tell the model where the card is: %q", created.Shown)
	}
	if created.ArtifactID != "snake-game" || created.Version != 1 || created.Kind != domain.ArtifactHTML {
		t.Fatalf("unexpected create result: %+v", created)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 DataArtifactChunk, got %d", len(chunks))
	}
	c1, ok := chunks[0].(stream.DataArtifactChunk)
	if !ok || c1.Data.ArtifactID != "snake-game" || c1.Data.Version != 1 {
		t.Fatalf("unexpected chunk 0: %#v", chunks[0])
	}

	updateOut, err := updateTool.Call(context.Background(), json.RawMessage(`{
		"artifactId": "snake-game",
		"edits": [
			{"old": "<h1>Snake</h1>", "new": "<h1>Super Snake</h1>"},
			{"old": "Score: 0", "new": "Score: 10"}
		]
	}`), emit)
	if err != nil {
		t.Fatalf("update_artifact edits: %v", err)
	}
	var updated struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(updateOut, &updated); err != nil || updated.Version != 2 {
		t.Fatalf("expected version 2, got out=%s err=%v", updateOut, err)
	}
	_, v2, _ := store.GetLatestArtifact(context.Background(), "snake-game")
	if v2.Content != "<h1>Super Snake</h1><p>Score: 10</p>" {
		t.Fatalf("unexpected v2 content: %q", v2.Content)
	}

	_, err = updateTool.Call(context.Background(), json.RawMessage(`{
		"artifactId": "snake-game",
		"content": "<h1>Rewritten</h1>"
	}`), emit)
	if err != nil {
		t.Fatalf("update_artifact full content: %v", err)
	}
	_, v3, _ := store.GetLatestArtifact(context.Background(), "snake-game")
	if v3.Version != 3 || v3.Content != "<h1>Rewritten</h1>" {
		t.Fatalf("unexpected v3: %+v", v3)
	}
	if len(chunks) != 3 {
		t.Fatalf("expected 3 DataArtifactChunks total, got %d", len(chunks))
	}
	// Each version is its own part, so a reply that creates and then updates
	// an artifact keeps one card per version.
	for i, want := range []string{"snake-game@v1", "snake-game@v2", "snake-game@v3"} {
		if got := chunks[i].(stream.DataArtifactChunk).ID; got != want {
			t.Fatalf("chunk %d id = %q, want %q", i, got, want)
		}
	}

	if _, err := updateTool.Call(context.Background(), json.RawMessage(`{
		"artifactId": "snake-game",
		"edits": [{"old": "nonexistent", "new": "x"}]
	}`), emit); err == nil {
		t.Fatal("expected error when edit old text is missing")
	}

	otherConvUpdate := artifact.NewUpdateTool(store, domain.NewConversationID(), msgID)
	if _, err := otherConvUpdate.Call(context.Background(), json.RawMessage(`{
		"artifactId": "snake-game",
		"content": "hijack"
	}`), emit); err == nil {
		t.Fatal("expected cross-conversation artifact update to be rejected")
	}
}

func TestCreateArtifactPicksAFreeIDWhenTheRequestedOneIsTaken(t *testing.T) {
	store := newMemoryArtifactStore()
	call := func(conv domain.ConversationID) domain.ArtifactID {
		t.Helper()
		tool := artifact.NewCreateTool(store, conv, domain.NewMessageID())
		out, err := tool.Call(context.Background(), json.RawMessage(`{"id":"landing","title":"Landing","kind":"html","content":"<p>hi</p>"}`), func(stream.Chunk) error { return nil })
		if err != nil {
			t.Fatalf("create_artifact: %v", err)
		}
		var res struct {
			ArtifactID domain.ArtifactID `json:"artifactId"`
		}
		if err := json.Unmarshal(out, &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return res.ArtifactID
	}

	if got := call(domain.NewConversationID()); got != "landing" {
		t.Fatalf("first create: got id %q, want landing", got)
	}
	if got := call(domain.NewConversationID()); got != "landing-2" {
		t.Fatalf("second create: got id %q, want landing-2", got)
	}
	if got := call(domain.NewConversationID()); got != "landing-3" {
		t.Fatalf("third create: got id %q, want landing-3", got)
	}
	if len(store.artifacts) != 3 {
		t.Fatalf("want 3 artifacts, got %d", len(store.artifacts))
	}
}
