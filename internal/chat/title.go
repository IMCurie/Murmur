package chat

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

const (
	titleSystemPrompt = "Generate a concise 3-6 word title for this conversation. Return only the title text without quotes or trailing punctuation."
	titleTimeout      = 30 * time.Second
	maxTitleRunes     = 80
	maxSnippetRunes   = 600
)

func (m *RunManager) maybeGenerateTitle(
	convID domain.ConversationID,
	currentModel domain.ModelRef,
	userText string,
	assistantText string,
) {
	if strings.TrimSpace(userText) == "" && strings.TrimSpace(assistantText) == "" {
		return
	}

	checkCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	conv, err := m.store.GetConversation(checkCtx, convID)
	cancel()
	if err != nil || !isDefaultTitle(conv.Title) {
		return
	}

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return
	}
	if _, active := m.titleInFlight[convID]; active {
		m.mu.Unlock()
		return
	}
	baseCtx := m.rootCtx
	m.titleInFlight[convID] = struct{}{}
	m.titleWG.Add(1)
	m.mu.Unlock()

	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.titleInFlight, convID)
			m.mu.Unlock()
			m.titleWG.Done()
		}()
		ctx, cancel := context.WithTimeout(baseCtx, titleTimeout)
		defer cancel()
		m.generateTitle(ctx, convID, currentModel, userText, assistantText)
	}()
}

func (m *RunManager) generateTitle(
	ctx context.Context,
	convID domain.ConversationID,
	currentModel domain.ModelRef,
	userText string,
	assistantText string,
) {
	titleModel := m.pickTitleModel(ctx, currentModel)
	adapter, err := m.newAdapter(ctx, titleModel.Provider)
	if err != nil {
		return
	}

	var prompt strings.Builder
	if u := trimRunes(strings.TrimSpace(userText), maxSnippetRunes); u != "" {
		prompt.WriteString("User: ")
		prompt.WriteString(u)
	}
	if a := trimRunes(strings.TrimSpace(assistantText), maxSnippetRunes); a != "" {
		if prompt.Len() > 0 {
			prompt.WriteString("\n\n")
		}
		prompt.WriteString("Assistant: ")
		prompt.WriteString(a)
	}

	req := provider.StepRequest{
		Model:  titleModel.Model,
		System: titleSystemPrompt,
		History: []domain.Message{
			{
				Role:  domain.RoleUser,
				Parts: []domain.Part{domain.TextPart{Text: prompt.String()}},
			},
		},
		Options: provider.ModelOptions{
			MaxTokens: 64,
		},
	}

	var raw strings.Builder
	_, err = adapter.Step(ctx, req, func(c stream.Chunk) error {
		if td, ok := c.(stream.TextDeltaChunk); ok {
			raw.WriteString(td.Delta)
		}
		return nil
	})
	if err != nil || ctx.Err() != nil {
		return
	}

	title := cleanTitle(raw.String())
	if title == "" {
		return
	}

	conv, err := m.store.GetConversation(ctx, convID)
	if err != nil || !isDefaultTitle(conv.Title) {
		return
	}
	if err := m.store.RenameConversation(ctx, convID, title); err != nil {
		return
	}
	if m.onConversationChanged != nil {
		m.onConversationChanged(convID)
	}
}

func (m *RunManager) pickTitleModel(ctx context.Context, current domain.ModelRef) domain.ModelRef {
	settings, err := m.store.GetAppSettings(ctx)
	if err == nil && settings.TitleModel != nil &&
		settings.TitleModel.Provider != "" && strings.TrimSpace(settings.TitleModel.Model) != "" {
		if _, err := m.store.GetProvider(ctx, settings.TitleModel.Provider); err == nil {
			return *settings.TitleModel
		}
	}

	models, err := m.store.ListModels(ctx, current.Provider)
	if err != nil || len(models) == 0 {
		return current
	}

	best := current
	bestTier := modelCostTier(current.Model)
	for _, info := range models {
		if !info.Enabled || strings.TrimSpace(info.Ref.Model) == "" {
			continue
		}
		tier := modelCostTier(info.Ref.Model)
		if tier < bestTier {
			bestTier = tier
			best = info.Ref
		}
	}
	return best
}

func modelCostTier(modelID string) int {
	lower := strings.ToLower(modelID)
	for _, kw := range []string{"nano", "flash-lite", "haiku", "mini", "small", "lite", "micro"} {
		if strings.Contains(lower, kw) {
			return 0
		}
	}
	for _, kw := range []string{"flash", "deepseek-chat"} {
		if strings.Contains(lower, kw) {
			return 1
		}
	}
	return 2
}

func isDefaultTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	return trimmed == "" || strings.EqualFold(trimmed, "new chat")
}

func cleanTitle(raw string) string {
	var line string
	for l := range strings.SplitSeq(raw, "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			line = l
			break
		}
	}
	line = strings.TrimLeft(line, "# ")
	line = strings.Trim(line, "\"'`“”‘’")
	line = strings.TrimSpace(line)
	line = strings.TrimRight(line, ".:;!?")
	line = strings.TrimSpace(line)
	return trimRunes(line, maxTitleRunes)
}

func trimRunes(s string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(s) <= limit {
		return s
	}
	n := 0
	for i := range s {
		if n == limit {
			return strings.TrimSpace(s[:i])
		}
		n++
	}
	return s
}

func extractFirstUserText(branch []domain.Message) string {
	for _, msg := range branch {
		if msg.Role != domain.RoleUser {
			continue
		}
		if txt := joinTextParts(msg.Parts); txt != "" {
			return txt
		}
	}
	return ""
}

func joinTextParts(parts []domain.Part) string {
	var b strings.Builder
	for _, p := range parts {
		tp, ok := p.(domain.TextPart)
		if !ok {
			continue
		}
		t := strings.TrimSpace(tp.Text)
		if t == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(t)
	}
	return b.String()
}
