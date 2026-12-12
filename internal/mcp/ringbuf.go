package mcp

import (
	"bytes"
	"sync"
)

const (
	DefaultLogCapacity = 1000
	maxLogLineBytes    = 16 * 1024
)

type LogBuffer struct {
	mu      sync.Mutex
	lines   []string
	head    int
	count   int
	partial bytes.Buffer
}

func NewLogBuffer(capacity int) *LogBuffer {
	if capacity <= 0 {
		capacity = DefaultLogCapacity
	}
	return &LogBuffer{
		lines: make([]string, capacity),
	}
}

func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	total := len(p)
	for len(p) > 0 {
		idx := bytes.IndexByte(p, '\n')
		if idx < 0 {
			b.appendPartial(p)
			break
		}
		b.appendPartial(p[:idx])
		b.flushPartialLocked()
		p = p[idx+1:]
	}
	return total, nil
}

func (b *LogBuffer) appendPartial(chunk []byte) {
	if b.partial.Len() >= maxLogLineBytes {
		return
	}
	remaining := maxLogLineBytes - b.partial.Len()
	if len(chunk) > remaining {
		chunk = chunk[:remaining]
	}
	b.partial.Write(chunk)
}

func (b *LogBuffer) flushPartialLocked() {
	line := b.partial.Bytes()
	if len(line) > 0 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	b.pushLocked(string(line))
	b.partial.Reset()
}

func (b *LogBuffer) pushLocked(line string) {
	capLen := len(b.lines)
	if b.count < capLen {
		b.lines[(b.head+b.count)%capLen] = line
		b.count++
		return
	}
	b.lines[b.head] = line
	b.head = (b.head + 1) % capLen
}

func (b *LogBuffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	hasPartial := b.partial.Len() > 0
	total := b.count
	if hasPartial {
		total++
	}
	if total == 0 {
		return nil
	}

	capLen := len(b.lines)
	start := 0
	if hasPartial && b.count == capLen {
		start = 1
		total = capLen
	}

	out := make([]string, 0, total)
	for i := start; i < b.count; i++ {
		out = append(out, b.lines[(b.head+i)%capLen])
	}
	if hasPartial {
		line := b.partial.Bytes()
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		out = append(out, string(line))
	}
	return out
}

func (b *LogBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.lines)
	b.head = 0
	b.count = 0
	b.partial.Reset()
}
