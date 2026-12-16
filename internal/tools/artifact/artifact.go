package artifact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/IMCurie/ai-chatbot/internal/tools"
)

type Store interface {
	CreateArtifact(ctx context.Context, artifact domain.Artifact, version domain.ArtifactVersion) error
	GetLatestArtifact(ctx context.Context, id domain.ArtifactID) (domain.Artifact, domain.ArtifactVersion, error)
	CreateArtifactVersion(ctx context.Context, version domain.ArtifactVersion) error
}

type Edit struct {
	Old string `json:"old"`
	New string `json:"new"`
}

type CreateTool struct {
	store          Store
	conversationID domain.ConversationID
	messageID      domain.MessageID
}

func NewCreateTool(store Store, conversationID domain.ConversationID, messageID domain.MessageID) *CreateTool {
	return &CreateTool{
		store:          store,
		conversationID: conversationID,
		messageID:      messageID,
	}
}

// sandboxRules tells the model what the preview can run, so a page does not
// depend on something the sandbox blocks. The app reports preview errors back.
const sandboxRules = "The preview runs offline in a sandboxed iframe with no network access: " +
	"put all CSS and JavaScript inline in the one document and load nothing from a URL " +
	"(no CDN scripts or stylesheets, web fonts, remote images, or fetch); use system fonts, inline SVG and data: URLs. " +
	"A react artifact is a single module whose default export is the component; it may import only from \"react\" " +
	"(hooks such as useState, useEffect, useMemo, useRef, useReducer) and a minimal \"recharts\" (BarChart, LineChart). " +
	"If the preview throws or renders nothing, the error is sent back to you to fix with update_artifact. " +
	whereShown

// whereShown says where the user sees an artifact, so the model does not point
// at it with "below" or 👇 from text that comes after its card.
const whereShown = "The user sees the artifact as a card at the point in your reply where you call this tool, " +
	"and it opens in a side panel; refer to it by its title, not as above, below or with a pointing emoji."

// freeID returns the id the model asked for, or the first of id-2, id-3, ...
// that no artifact has yet: ids are shared by every conversation, and a model
// that names its artifacts "landing-page" in each one should not fail for it.
// It returns "" when none is free, for the caller to make one up.
func (t *CreateTool) freeID(ctx context.Context, want domain.ArtifactID) domain.ArtifactID {
	for n := 1; n <= 20; n++ {
		cand := want
		if n > 1 {
			parsed, err := domain.ParseArtifactID(fmt.Sprintf("%s-%d", want, n))
			if err != nil {
				return ""
			}
			cand = parsed
		}
		if _, _, err := t.store.GetLatestArtifact(ctx, cand); err != nil {
			return cand
		}
	}
	return ""
}

func (t *CreateTool) Spec() tools.Spec {
	return tools.Spec{
		Name:        tools.NameCreateArtifact,
		Description: "Create a new standalone artifact (HTML, React, SVG, Mermaid, or Markdown) and display it in the artifact panel. " + sandboxRules,
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "id": {
      "type": "string",
      "description": "Optional stable artifact identifier"
    },
    "title": {
      "type": "string",
      "description": "Short display title for the artifact"
    },
    "kind": {
      "type": "string",
      "enum": ["html", "react", "svg", "mermaid", "markdown"]
    },
    "content": {
      "type": "string",
      "description": "Full source content of the artifact"
    }
  },
  "required": ["title", "kind", "content"],
  "additionalProperties": false
}`),
	}
}

func (t *CreateTool) Call(ctx context.Context, input json.RawMessage, emit func(stream.Chunk) error) (json.RawMessage, error) {
	if t.store == nil {
		return nil, errors.New("artifact: store is required")
	}

	var args struct {
		ID      string              `json:"id"`
		Title   string              `json:"title"`
		Kind    domain.ArtifactKind `json:"kind"`
		Content string              `json:"content"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("artifact: invalid create input: %w", err)
	}

	title := strings.TrimSpace(args.Title)
	if title == "" {
		return nil, errors.New("artifact: title is required")
	}
	if !args.Kind.Valid() {
		return nil, fmt.Errorf("artifact: invalid kind %q", args.Kind)
	}
	if args.Content == "" {
		return nil, errors.New("artifact: content is required")
	}

	var id domain.ArtifactID
	if strings.TrimSpace(args.ID) != "" {
		parsed, err := domain.ParseArtifactID(strings.TrimSpace(args.ID))
		if err != nil {
			return nil, fmt.Errorf("artifact: %w", err)
		}
		id = t.freeID(ctx, parsed)
	}
	if id == "" {
		u, err := uuid.NewV7()
		if err != nil {
			return nil, fmt.Errorf("artifact: generate id: %w", err)
		}
		id = domain.ArtifactID(u.String())
	}

	art := domain.Artifact{
		ID:             id,
		ConversationID: t.conversationID,
		Kind:           args.Kind,
		Title:          title,
	}
	ver := domain.ArtifactVersion{
		ArtifactID: id,
		Version:    1,
		MessageID:  t.messageID,
		Content:    args.Content,
		CreatedAt:  time.Now().UTC(),
	}

	if err := t.store.CreateArtifact(ctx, art, ver); err != nil {
		return nil, fmt.Errorf("artifact: create: %w", err)
	}

	if err := emitArtifactChunk(emit, art, ver.Version); err != nil {
		return nil, err
	}

	return marshalArtifactResult(art, ver.Version)
}

type UpdateTool struct {
	store          Store
	conversationID domain.ConversationID
	messageID      domain.MessageID
}

func NewUpdateTool(store Store, conversationID domain.ConversationID, messageID domain.MessageID) *UpdateTool {
	return &UpdateTool{
		store:          store,
		conversationID: conversationID,
		messageID:      messageID,
	}
}

func (t *UpdateTool) Spec() tools.Spec {
	return tools.Spec{
		Name:        tools.NameUpdateArtifact,
		Description: "Update an existing artifact by replacing its full content or applying targeted old/new text edits, creating a new version. Prefer edits for small fixes. " + sandboxRules,
		InputSchema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "artifactId": {
      "type": "string",
      "description": "ID of the artifact to update"
    },
    "content": {
      "type": "string",
      "description": "Full replacement content (mutually exclusive with edits)"
    },
    "edits": {
      "type": "array",
      "description": "Ordered list of exact text replacements (mutually exclusive with content)",
      "items": {
        "type": "object",
        "properties": {
          "old": { "type": "string" },
          "new": { "type": "string" }
        },
        "required": ["old", "new"],
        "additionalProperties": false
      }
    }
  },
  "required": ["artifactId"],
  "additionalProperties": false
}`),
	}
}

func (t *UpdateTool) Call(ctx context.Context, input json.RawMessage, emit func(stream.Chunk) error) (json.RawMessage, error) {
	if t.store == nil {
		return nil, errors.New("artifact: store is required")
	}

	var args struct {
		ArtifactID string  `json:"artifactId"`
		Content    *string `json:"content"`
		Edits      []Edit  `json:"edits"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return nil, fmt.Errorf("artifact: invalid update input: %w", err)
	}

	id, err := domain.ParseArtifactID(strings.TrimSpace(args.ArtifactID))
	if err != nil {
		return nil, fmt.Errorf("artifact: %w", err)
	}

	hasContent := args.Content != nil
	hasEdits := len(args.Edits) > 0
	if hasContent == hasEdits {
		return nil, errors.New("artifact: provide either content or edits")
	}

	art, latest, err := t.store.GetLatestArtifact(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("artifact: get latest: %w", err)
	}
	if t.conversationID != "" && art.ConversationID != "" && art.ConversationID != t.conversationID {
		return nil, fmt.Errorf("artifact: %q belongs to a different conversation", id)
	}

	var nextContent string
	if hasContent {
		nextContent = *args.Content
	} else {
		nextContent, err = applyEdits(latest.Content, args.Edits)
		if err != nil {
			return nil, err
		}
	}

	nextVer := domain.ArtifactVersion{
		ArtifactID: id,
		Version:    latest.Version + 1,
		MessageID:  t.messageID,
		Content:    nextContent,
		CreatedAt:  time.Now().UTC(),
	}
	if err := t.store.CreateArtifactVersion(ctx, nextVer); err != nil {
		return nil, fmt.Errorf("artifact: create version: %w", err)
	}

	if err := emitArtifactChunk(emit, art, nextVer.Version); err != nil {
		return nil, err
	}

	return marshalArtifactResult(art, nextVer.Version)
}

func applyEdits(content string, edits []Edit) (string, error) {
	cur := content
	for i, e := range edits {
		if e.Old == "" {
			return "", fmt.Errorf("artifact: edit[%d]: old text must not be empty", i)
		}
		count := strings.Count(cur, e.Old)
		switch count {
		case 0:
			return "", fmt.Errorf("artifact: edit[%d]: old text not found", i)
		case 1:
			cur = strings.Replace(cur, e.Old, e.New, 1)
		default:
			return "", fmt.Errorf("artifact: edit[%d]: old text matched %d times; provide more context", i, count)
		}
	}
	return cur, nil
}

func emitArtifactChunk(emit func(stream.Chunk) error, art domain.Artifact, version int) error {
	if emit == nil {
		return nil
	}
	return emit(stream.DataArtifactChunk{
		// One part per version: a message that creates and then updates an
		// artifact keeps a card for each version instead of merging them.
		ID: fmt.Sprintf("%s@v%d", art.ID, version),
		Data: stream.ArtifactData{
			ArtifactID: art.ID,
			Version:    version,
			Title:      art.Title,
			Kind:       art.Kind,
		},
	})
}

func marshalArtifactResult(art domain.Artifact, version int) (json.RawMessage, error) {
	return json.Marshal(struct {
		ArtifactID domain.ArtifactID   `json:"artifactId"`
		Version    int                 `json:"version"`
		Title      string              `json:"title"`
		Kind       domain.ArtifactKind `json:"kind"`
		Shown      string              `json:"shown"`
	}{
		ArtifactID: art.ID,
		Version:    version,
		Title:      art.Title,
		Kind:       art.Kind,
		Shown:      "Shown to the user as a card at this point in your reply, before anything you write next, and open in the side panel.",
	})
}
