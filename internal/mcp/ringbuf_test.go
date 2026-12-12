package mcp

import (
	"fmt"
	"slices"
	"sync"
	"testing"
)

func TestLogBufferWrapAndPartialLines(t *testing.T) {
	buf := NewLogBuffer(4)

	_, _ = buf.Write([]byte("line-1\r\nline-"))
	_, _ = buf.Write([]byte("2\nline-3\n"))

	want := []string{"line-1", "line-2", "line-3"}
	if got := buf.Lines(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	_, _ = buf.Write([]byte("line-4\nline-5\nline-6\n"))
	wantWrapped := []string{"line-3", "line-4", "line-5", "line-6"}
	if got := buf.Lines(); !slices.Equal(got, wantWrapped) {
		t.Fatalf("after wrap got %v, want %v", got, wantWrapped)
	}

	_, _ = buf.Write([]byte("partial-tail"))
	wantPartial := []string{"line-4", "line-5", "line-6", "partial-tail"}
	if got := buf.Lines(); !slices.Equal(got, wantPartial) {
		t.Fatalf("with partial tail got %v, want %v", got, wantPartial)
	}

	_, _ = buf.Write([]byte("-done\n"))
	wantCompleted := []string{"line-4", "line-5", "line-6", "partial-tail-done"}
	if got := buf.Lines(); !slices.Equal(got, wantCompleted) {
		t.Fatalf("after completing tail got %v, want %v", got, wantCompleted)
	}
}

func TestLogBufferDefaultCapacity1000AndConcurrency(t *testing.T) {
	buf := NewLogBuffer(0)

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 350 {
				_, _ = fmt.Fprintf(buf, "g%d-line-%d\n", id, i)
			}
		}(g)
	}
	wg.Wait()

	lines := buf.Lines()
	if len(lines) != DefaultLogCapacity {
		t.Fatalf("got %d lines, want %d", len(lines), DefaultLogCapacity)
	}
}
