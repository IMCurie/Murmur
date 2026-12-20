package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/store"
	"github.com/egoist/mygo"
)

type ConversationListPage struct {
	Items      []domain.Conversation `json:"items"`
	NextCursor string                `json:"nextCursor,omitempty"`
}

type MessageDTO struct {
	ID             string               `json:"id"`
	ConversationID string               `json:"conversationId"`
	ParentID       *string              `json:"parentId"`
	Role           domain.Role          `json:"role"`
	Parts          []json.RawMessage    `json:"parts"`
	Model          *domain.ModelRef     `json:"model,omitempty"`
	Usage          *domain.Usage        `json:"usage,omitempty"`
	Status         domain.MessageStatus `json:"status"`
	ErrorText      string               `json:"errorText,omitempty"`
	CreatedAt      time.Time            `json:"createdAt"`
	// DurationMs is how long a reply worked.
	DurationMs int64 `json:"durationMs,omitempty"`
}

type BranchSiblings struct {
	ParentID     string   `json:"parentId"`
	SiblingIDs   []string `json:"siblingIds"`
	CurrentIndex int      `json:"currentIndex"`
	Total        int      `json:"total"`
}

type ConversationDetail struct {
	Conversation domain.Conversation       `json:"conversation"`
	Model        *domain.ModelRef          `json:"model,omitempty"`
	Messages     []MessageDTO              `json:"messages"`
	Branches     map[string]BranchSiblings `json:"branches"`
	RunState     string                    `json:"runState"`
}

type ConversationService struct {
	rt *Runtime
}

func (s *ConversationService) List(ctx context.Context, cursor string, limit int) (ConversationListPage, error) {
	items, nextCursor, err := s.rt.store.ListConversations(ctx, cursor, limit)
	if err != nil {
		return ConversationListPage{}, err
	}
	if items == nil {
		items = []domain.Conversation{}
	}
	return ConversationListPage{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

func (s *ConversationService) Get(ctx context.Context, id string) (ConversationDetail, error) {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return ConversationDetail{}, err
	}
	conv, err := s.rt.store.GetConversation(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	modelRef, err := s.rt.store.GetConversationModel(ctx, convID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return ConversationDetail{}, err
	}

	var branch []domain.Message
	if conv.ActiveLeafID != nil {
		branch, err = s.rt.store.GetBranch(ctx, convID, *conv.ActiveLeafID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return ConversationDetail{}, err
		}
	}

	messages := make([]MessageDTO, 0, len(branch))
	branches := make(map[string]BranchSiblings, len(branch))
	for _, msg := range branch {
		dto, err := toMessageDTO(msg)
		if err != nil {
			return ConversationDetail{}, err
		}
		messages = append(messages, dto)

		siblings, err := s.rt.store.ListChildren(ctx, convID, msg.ParentID)
		if err != nil {
			return ConversationDetail{}, err
		}
		ids := make([]string, 0, len(siblings))
		curIdx := 0
		for i, sib := range siblings {
			ids = append(ids, string(sib.ID))
			if sib.ID == msg.ID {
				curIdx = i
			}
		}
		parentKey := ""
		if msg.ParentID != nil {
			parentKey = string(*msg.ParentID)
		}
		branches[string(msg.ID)] = BranchSiblings{
			ParentID:     parentKey,
			SiblingIDs:   ids,
			CurrentIndex: curIdx,
			Total:        len(ids),
		}
	}

	runState := string(domain.RunIdle)
	if active, ok := s.rt.runs.ActiveState(convID); ok {
		runState = string(active)
	} else if len(branch) > 0 && branch[len(branch)-1].Status == domain.StatusAwaitingApproval {
		runState = string(domain.RunAwaitingApproval)
	}

	return ConversationDetail{
		Conversation: conv,
		Model:        modelRef,
		Messages:     messages,
		Branches:     branches,
		RunState:     runState,
	}, nil
}

func (s *ConversationService) SwitchBranch(ctx context.Context, id, leafID string) (ConversationDetail, error) {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return ConversationDetail{}, err
	}
	targetID, err := domain.ParseMessageID(leafID)
	if err != nil {
		return ConversationDetail{}, err
	}

	resolvedLeaf, err := s.resolveDescendantLeaf(ctx, convID, targetID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if err := s.rt.store.SwitchBranch(ctx, convID, resolvedLeaf); err != nil {
		return ConversationDetail{}, err
	}
	return s.Get(ctx, string(convID))
}

func (s *ConversationService) Rename(ctx context.Context, id, title string) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return errors.New("conversation: title cannot be empty")
	}
	if err := s.rt.store.RenameConversation(ctx, convID, trimmed); err != nil {
		return err
	}
	s.rt.broadcastConversationChanged(ConversationChangedEvent{ConversationID: string(convID)})
	return nil
}

func (s *ConversationService) UpdateSystemPrompt(ctx context.Context, id, prompt string) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	if err := s.rt.store.UpdateConversationSystemPrompt(ctx, convID, prompt); err != nil {
		return err
	}
	s.rt.broadcastConversationChanged(ConversationChangedEvent{ConversationID: string(convID)})
	return nil
}

func (s *ConversationService) Delete(ctx context.Context, id string) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	if err := s.rt.runs.DeleteWorkspace(convID); err != nil {
		return err
	}
	if err := s.rt.store.DeleteConversation(ctx, convID); err != nil {
		return err
	}
	s.rt.broadcastConversationChanged(ConversationChangedEvent{
		ConversationID: string(convID),
		Deleted:        true,
	})
	return nil
}

// ListPinned returns pinned conversations, most recently pinned first. List
// leaves them out, so paging the history never shows a pinned chat twice.
func (s *ConversationService) ListPinned(ctx context.Context) ([]domain.Conversation, error) {
	return s.rt.store.ListPinnedConversations(ctx)
}

func (s *ConversationService) SetPinned(ctx context.Context, id string, pinned bool) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	if err := s.rt.store.SetConversationPinned(ctx, convID, pinned); err != nil {
		return err
	}
	s.rt.broadcastConversationChanged(ConversationChangedEvent{ConversationID: string(convID)})
	return nil
}

// ExportMarkdown asks where to save the conversation's current branch as
// Markdown and writes it there. It returns the saved path, or "" if the
// person canceled.
func (s *ConversationService) ExportMarkdown(ctx context.Context, id string) (string, error) {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return "", err
	}
	conv, err := s.rt.store.GetConversation(ctx, convID)
	if err != nil {
		return "", err
	}
	var branch []domain.Message
	if conv.ActiveLeafID != nil {
		if branch, err = s.rt.store.GetBranch(ctx, convID, *conv.ActiveLeafID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	names := s.modelNames(ctx, branch)
	doc := renderMarkdown(conv, branch, func(ref domain.ModelRef) string {
		if n := names[ref]; n != "" {
			return n
		}
		return ref.Model
	}, time.Now())

	dest, err := s.rt.saveFile(mygo.CallerWindow(ctx), exportFilename(conv.Title))
	if err != nil || dest == "" {
		return "", err
	}
	if err := os.WriteFile(dest, []byte(doc), 0o644); err != nil {
		return "", fmt.Errorf("conversation: write export: %w", err)
	}
	return dest, nil
}

// modelNames maps the models used in branch to their display names.
func (s *ConversationService) modelNames(ctx context.Context, branch []domain.Message) map[domain.ModelRef]string {
	names := map[domain.ModelRef]string{}
	seen := map[domain.ProviderID]bool{}
	for _, m := range branch {
		if m.Model == nil || seen[m.Model.Provider] {
			continue
		}
		seen[m.Model.Provider] = true
		models, err := s.rt.store.ListModels(ctx, m.Model.Provider)
		if err != nil {
			continue
		}
		for _, mi := range models {
			if mi.DisplayName != "" {
				names[mi.Ref] = mi.DisplayName
			}
		}
	}
	return names
}

func (s *ConversationService) Search(ctx context.Context, query string) ([]store.SearchResult, error) {
	results, err := s.rt.store.SearchConversations(ctx, query)
	if err != nil {
		return nil, err
	}
	if results == nil {
		return []store.SearchResult{}, nil
	}
	return results, nil
}

func (s *ConversationService) resolveDescendantLeaf(ctx context.Context, convID domain.ConversationID, start domain.MessageID) (domain.MessageID, error) {
	msg, err := s.rt.store.GetMessage(ctx, start)
	if err != nil {
		return "", err
	}
	if msg.ConversationID != convID {
		return "", store.ErrNotFound
	}

	cur := start
	for range 10000 {
		children, err := s.rt.store.ListChildren(ctx, convID, &cur)
		if err != nil {
			return "", err
		}
		if len(children) == 0 {
			return cur, nil
		}
		cur = children[len(children)-1].ID
	}
	return cur, nil
}

func toMessageDTO(msg domain.Message) (MessageDTO, error) {
	rawParts := make([]json.RawMessage, 0, len(msg.Parts))
	for i, part := range msg.Parts {
		b, err := domain.MarshalPart(part)
		if err != nil {
			return MessageDTO{}, fmt.Errorf("conversation: marshal message %s part %d: %w", msg.ID, i, err)
		}
		rawParts = append(rawParts, json.RawMessage(b))
	}

	var parentID *string
	if msg.ParentID != nil {
		p := string(*msg.ParentID)
		parentID = &p
	}

	return MessageDTO{
		ID:             string(msg.ID),
		ConversationID: string(msg.ConversationID),
		ParentID:       parentID,
		Role:           msg.Role,
		Parts:          rawParts,
		Model:          msg.Model,
		Usage:          msg.Usage,
		Status:         msg.Status,
		ErrorText:      msg.ErrorText,
		CreatedAt:      msg.CreatedAt,
		DurationMs:     msg.DurationMs,
	}, nil
}
