package chat

import (
	"context"
	"testing"
	"time"

	"github.com/IMCurie/ai-chatbot/internal/stream"
)

func TestAThoughtWithNoWordsIsStillTimed(t *testing.T) {
	clock := time.Unix(0, 0)
	w := newThoughtWatcher(context.Background(), nil, "", nil, func(stream.Chunk) error { return nil })
	w.now = func() time.Time { return clock }

	think := func(id string, took time.Duration) []stream.Chunk {
		w.observe(stream.ReasoningStartChunk{ID: id})
		clock = clock.Add(took)
		return w.observe(stream.ReasoningEndChunk{ID: id})
	}

	out := think("r0", 18*time.Second)
	if len(out) != 1 {
		t.Fatalf("a long thought kept to itself should still be timed, got %v", out)
	}
	if got := out[0].(stream.DataThoughtChunk); got.ID != "thought-0" || got.Data.DurationMs != 18_000 || len(got.Data.Lines) != 0 {
		t.Fatalf("want an 18s thought with no lines, got %+v", got)
	}

	if out := think("r1", 200*time.Millisecond); len(out) != 0 {
		t.Fatalf("a blink of an empty thought says nothing, got %v", out)
	}
}
