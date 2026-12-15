package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/chat"
	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/stream"
	"github.com/egoist/mygo"
)

const prepareRunTimeout = 30 * time.Second

type UserInputDTO struct {
	ID    string            `json:"id"`
	Text  string            `json:"text"`
	Files []domain.FilePart `json:"files,omitempty"`
}

type SendRequest struct {
	ConversationID string               `json:"conversationId"`
	Trigger        string               `json:"trigger"`
	ParentID       *string              `json:"parentId,omitempty"`
	UserMessage    *UserInputDTO        `json:"userMessage,omitempty"`
	RegenerateID   *string              `json:"regenerateId,omitempty"`
	Approvals      []chat.ApprovalReply `json:"approvals,omitempty"`
	Model          domain.ModelRef      `json:"model"`
	Skills         []string             `json:"skills,omitempty"`
	Options        chat.RunOptions      `json:"options,omitempty"`
	// Temporary and SystemPrompt set up a new conversation; both are
	// ignored once it exists.
	Temporary    bool   `json:"temporary,omitempty"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
}

type ChatService struct {
	rt *Runtime
}

func (s *ChatService) Send(ctx context.Context, req SendRequest, out *mygo.Channel[json.RawMessage]) error {
	if out == nil {
		return errors.New("chat: output channel is required")
	}
	return s.sendTo(ctx, req, out.Send)
}

func (s *ChatService) sendTo(ctx context.Context, req SendRequest, send func(json.RawMessage) error) error {
	startReq, err := toStartRequest(req)
	if err != nil {
		return err
	}

	prepCtx, cancel := context.WithTimeout(context.Background(), prepareRunTimeout)
	run, err := s.rt.runs.Start(prepCtx, startReq)
	cancel()
	if err != nil {
		return err
	}

	chunks, unsubscribe := run.Attach(0)
	return streamRunChunks(ctx, chunks, unsubscribe, send)
}

func (s *ChatService) Attach(ctx context.Context, id string, from int, out *mygo.Channel[json.RawMessage]) error {
	if out == nil {
		return errors.New("chat: output channel is required")
	}
	return s.attachTo(ctx, id, from, out.Send)
}

func (s *ChatService) attachTo(ctx context.Context, id string, from int, send func(json.RawMessage) error) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	chunks, unsubscribe, err := s.rt.runs.Attach(convID, from)
	if err != nil {
		return err
	}
	return streamRunChunks(ctx, chunks, unsubscribe, send)
}

func (s *ChatService) Stop(id string) error {
	convID, err := domain.ParseConversationID(id)
	if err != nil {
		return err
	}
	if err := s.rt.runs.Stop(convID); err != nil && !errors.Is(err, chat.ErrRunNotFound) {
		return err
	}
	return nil
}

func (s *ChatService) ActiveStates() map[string]string {
	states := s.rt.runs.ActiveStates()
	out := make(map[string]string, len(states))
	for id, st := range states {
		out[string(id)] = string(st)
	}
	return out
}

func streamRunChunks(
	ctx context.Context,
	chunks <-chan stream.Chunk,
	unsubscribe func(),
	send func(json.RawMessage) error,
) error {
	defer unsubscribe()
	if ctx == nil {
		ctx = context.Background()
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case chunk, ok := <-chunks:
			if !ok {
				return nil
			}
			raw, err := stream.MarshalChunk(chunk)
			if err != nil {
				return fmt.Errorf("chat: marshal chunk: %w", err)
			}
			if err := send(json.RawMessage(raw)); err != nil {
				if errors.Is(err, mygo.ErrChannelClosed) || ctx.Err() != nil {
					return nil
				}
				return err
			}
		}
	}
}

func toStartRequest(req SendRequest) (chat.StartRequest, error) {
	convID, err := domain.ParseConversationID(req.ConversationID)
	if err != nil {
		return chat.StartRequest{}, err
	}
	trigger := chat.Trigger(strings.TrimSpace(req.Trigger))
	if !trigger.Valid() {
		return chat.StartRequest{}, fmt.Errorf("chat: invalid trigger %q", req.Trigger)
	}

	out := chat.StartRequest{
		ConversationID: convID,
		Trigger:        trigger,
		Approvals:      req.Approvals,
		Model:          req.Model,
		Options:        req.Options,
		Temporary:      req.Temporary,
		SystemPrompt:   req.SystemPrompt,
	}

	if req.ParentID != nil && strings.TrimSpace(*req.ParentID) != "" {
		pid, err := domain.ParseMessageID(*req.ParentID)
		if err != nil {
			return chat.StartRequest{}, err
		}
		out.ParentID = &pid
	}

	if req.RegenerateID != nil && strings.TrimSpace(*req.RegenerateID) != "" {
		rid, err := domain.ParseMessageID(*req.RegenerateID)
		if err != nil {
			return chat.StartRequest{}, err
		}
		out.RegenerateID = &rid
	}

	if req.UserMessage != nil {
		mid, err := domain.ParseMessageID(req.UserMessage.ID)
		if err != nil {
			return chat.StartRequest{}, err
		}
		out.UserMessage = &chat.UserInput{
			ID:    mid,
			Text:  req.UserMessage.Text,
			Files: req.UserMessage.Files,
		}
	}

	if len(req.Skills) > 0 {
		out.Skills = make([]domain.SkillName, 0, len(req.Skills))
		for _, raw := range req.Skills {
			name, err := domain.ParseSkillName(raw)
			if err != nil {
				return chat.StartRequest{}, err
			}
			out.Skills = append(out.Skills, name)
		}
	}

	return out, nil
}
