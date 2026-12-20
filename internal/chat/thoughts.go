package chat

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/provider"
	"github.com/IMCurie/ai-chatbot/internal/stream"
)

const (
	thoughtSystemPrompt = "You write the progress notes a chat app shows while an AI model thinks. " +
		"Given the latest stretch of its private reasoning, write one short line saying what it is working on now: " +
		"a present-progressive phrase of at most 12 words, such as \"Planning the page layout\" or \"正在规划页面结构\". " +
		"Write it in the language of the request it is answering. Describe the work itself; do not mention the user, " +
		"the model or the reasoning. Return only the line, without quotes."

	// A stretch of thinking is summed up once it has this many characters...
	thoughtMinRunes = 400
	// ...and no sooner than this after the last summary of the same thought.
	thoughtMinGap = 5 * time.Second
	// The end of a thought is summed up if it adds this much, or if nothing was yet.
	thoughtTailRunes = 120
	// The reasoning sent for one summary, from its end.
	thoughtMaxInputRunes = 2500
	thoughtMaxLines      = 24
	thoughtMaxLineRunes  = 90
	thoughtCallTimeout   = 20 * time.Second
	thoughtSettleTimeout = 4 * time.Second
	// A thought with no words is shown, as time the model kept to itself,
	// once it has taken this long; a blink of one says nothing.
	hiddenThoughtMin = time.Second
)

// summarizeFunc turns a stretch of reasoning into one line, given the
// request it answers and the line before it.
type summarizeFunc func(ctx context.Context, request, previous, reasoning string) (string, error)

// thoughtWatcher follows a run's reasoning as it streams. It times each
// thought, and, when summaries are on, has a small model write a line for
// each stretch of it, as data-thought chunks the app shows in its place.
type thoughtWatcher struct {
	ctx       context.Context
	emit      func(stream.Chunk) error
	summarize summarizeFunc // nil: time thoughts only
	request   string
	now       func() time.Time

	mu     sync.Mutex
	next   int                 // the index the next reasoning part gets
	active map[string]*thought // by reasoning chunk id, while it streams
	wg     sync.WaitGroup
}

type thought struct {
	index    int
	start    time.Time
	duration time.Duration
	text     strings.Builder
	sent     int // bytes of text already handed to a summary
	lines    []string
	starts   []int // where each line's reasoning begins, in code points
	busy     bool
	lastCall time.Time
	ended    bool
}

func newThoughtWatcher(ctx context.Context, initial []domain.Part, request string, summarize summarizeFunc, emit func(stream.Chunk) error) *thoughtWatcher {
	next := 0
	for _, p := range initial {
		if _, ok := p.(domain.ReasoningPart); ok {
			next++
		}
	}
	return &thoughtWatcher{
		ctx:       ctx,
		emit:      emit,
		summarize: summarize,
		request:   request,
		now:       time.Now,
		next:      next,
		active:    make(map[string]*thought),
	}
}

func (t *thought) chunk() stream.DataThoughtChunk {
	return stream.DataThoughtChunk{
		ID: fmt.Sprintf("thought-%d", t.index),
		Data: stream.ThoughtData{
			Index:      t.index,
			DurationMs: t.duration.Milliseconds(),
			Lines:      append([]string(nil), t.lines...),
			Starts:     append([]int(nil), t.starts...),
		},
	}
}

// observe sees every chunk the run emits, in order. It returns chunks to emit
// right after it; summaries come later, from their own goroutines.
func (w *thoughtWatcher) observe(c stream.Chunk) []stream.Chunk {
	w.mu.Lock()
	defer w.mu.Unlock()
	switch v := c.(type) {
	case stream.ReasoningStartChunk:
		w.active[v.ID] = &thought{index: w.next, start: w.now()}
		w.next++
	case stream.ReasoningDeltaChunk:
		if t := w.active[v.ID]; t != nil {
			t.text.WriteString(v.Delta)
			w.schedule(t)
		}
	case stream.ReasoningEndChunk:
		t := w.active[v.ID]
		if t == nil {
			return nil
		}
		delete(w.active, v.ID)
		t.ended = true
		t.duration = w.now().Sub(t.start)
		w.schedule(t)
		if strings.TrimSpace(t.text.String()) == "" && t.duration < hiddenThoughtMin {
			return nil
		}
		return []stream.Chunk{t.chunk()}
	}
	return nil
}

// schedule starts a summary of the thought's newest stretch when it is long
// enough, or when the thought has ended. One runs at a time for a thought.
// The caller holds w.mu.
func (w *thoughtWatcher) schedule(t *thought) {
	if w.summarize == nil || t.busy || w.ctx.Err() != nil || len(t.lines) >= thoughtMaxLines {
		return
	}
	text := t.text.String()
	pending := text[t.sent:]
	runes := utf8.RuneCountInString(strings.TrimSpace(pending))
	cut := len(pending)
	if t.ended {
		if runes == 0 || (len(t.lines) > 0 && runes < thoughtTailRunes) {
			return
		}
	} else {
		if runes < thoughtMinRunes || w.now().Sub(t.lastCall) < thoughtMinGap {
			return
		}
		// Sum up whole sentences; the rest waits for the next stretch.
		if i := lastBreak(pending); i > 0 {
			cut = i
		}
	}
	segment := strings.TrimSpace(pending[:cut])
	// The first line covers everything before it, even a stretch whose
	// summary failed; a later one begins where its stretch does.
	from := 0
	if len(t.lines) > 0 {
		from = utf8.RuneCountInString(text[:t.sent])
	}
	t.sent += cut
	t.busy = true
	t.lastCall = w.now()
	previous := ""
	if n := len(t.lines); n > 0 {
		previous = t.lines[n-1]
	}

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ctx, cancel := context.WithTimeout(w.ctx, thoughtCallTimeout)
		line, err := w.summarize(ctx, w.request, previous, segment)
		cancel()
		line = cleanThoughtLine(line)

		w.mu.Lock()
		t.busy = false
		changed := err == nil && line != "" && line != previous
		if changed {
			t.lines = append(t.lines, line)
			t.starts = append(t.starts, from)
		}
		var out stream.Chunk
		if changed {
			out = t.chunk()
		}
		// More may have come, or the thought may have ended, while this ran.
		w.schedule(t)
		w.mu.Unlock()

		if out != nil {
			_ = w.emit(out)
		}
	}()
}

// wait gives summaries in flight up to d to land.
func (w *thoughtWatcher) wait(d time.Duration) {
	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// lastBreak is the end of the last sentence or line in s, or 0.
func lastBreak(s string) int {
	best := 0
	for _, sep := range []string{"\n", ". ", "? ", "! ", "。", "？", "！"} {
		if i := strings.LastIndex(s, sep); i >= 0 && i+len(sep) > best {
			best = i + len(sep)
		}
	}
	return best
}

func cleanThoughtLine(raw string) string {
	line := cleanTitle(raw)
	line = strings.TrimRight(line, "。．…")
	return trimRunes(strings.TrimSpace(line), thoughtMaxLineRunes)
}

// lastUserText is the newest user message, which a thought is answering.
func lastUserText(branch []domain.Message) string {
	for i := len(branch) - 1; i >= 0; i-- {
		if branch[i].Role != domain.RoleUser {
			continue
		}
		if txt := joinTextParts(branch[i].Parts); txt != "" {
			return txt
		}
	}
	return ""
}

// thoughtSummarizer sums up thinking with the model that titles chats,
// resolved once, on first use.
func (m *RunManager) thoughtSummarizer(current domain.ModelRef) summarizeFunc {
	var (
		once    sync.Once
		model   domain.ModelRef
		adapter provider.Adapter
		err     error
	)
	return func(ctx context.Context, request, previous, reasoning string) (string, error) {
		once.Do(func() {
			model = m.pickTitleModel(ctx, current)
			adapter, err = m.newAdapter(ctx, model.Provider)
		})
		if err != nil {
			return "", err
		}

		var prompt strings.Builder
		if r := trimRunes(strings.TrimSpace(request), maxSnippetRunes); r != "" {
			prompt.WriteString("Request: ")
			prompt.WriteString(r)
			prompt.WriteString("\n\n")
		}
		if previous != "" {
			prompt.WriteString("Previous note: ")
			prompt.WriteString(previous)
			prompt.WriteString("\n\n")
		}
		prompt.WriteString("Reasoning:\n")
		prompt.WriteString(lastRunes(reasoning, thoughtMaxInputRunes))

		req := provider.StepRequest{
			Model:   model.Model,
			System:  thoughtSystemPrompt,
			History: []domain.Message{{Role: domain.RoleUser, Parts: []domain.Part{domain.TextPart{Text: prompt.String()}}}},
			Options: provider.ModelOptions{MaxTokens: 256},
		}
		var out strings.Builder
		_, stepErr := adapter.Step(ctx, req, func(c stream.Chunk) error {
			if td, ok := c.(stream.TextDeltaChunk); ok {
				out.WriteString(td.Delta)
			}
			return nil
		})
		return out.String(), stepErr
	}
}

// lastRunes is the end of s, at most n runes of it.
func lastRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	skip := utf8.RuneCountInString(s) - n
	for i := range s {
		if skip == 0 {
			return s[i:]
		}
		skip--
	}
	return s
}
