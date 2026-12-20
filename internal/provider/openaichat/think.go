package openaichat

import "strings"

const (
	thinkOpen  = "<think>"
	thinkClose = "</think>"
)

// segment is a stretch of streamed content: reasoning, or the reply's text.
type segment struct {
	reasoning bool
	text      string
}

// thinkSplitter takes the reasoning out of content that carries it inline,
// as models such as DeepSeek R1 and Qwen do through some servers: a reply
// that opens with <think>…</think>. Only a tag at the very start counts, so
// a reply that mentions the tag later is left as it is. Tags may be split
// across deltas; what could still turn out to be one is held back.
type thinkSplitter struct {
	state   int // splitDetect, splitThink or splitText
	pending string
	// trim drops the whitespace between </think> and the reply.
	trim bool
}

const (
	splitDetect = iota
	splitThink
	splitText
)

// feed takes the next delta of content and returns what it can say yet.
func (s *thinkSplitter) feed(delta string) []segment {
	var out []segment
	s.pending += delta
	for s.pending != "" {
		switch s.state {
		case splitDetect:
			lead := strings.TrimLeft(s.pending, " \t\r\n")
			switch {
			case strings.HasPrefix(lead, thinkOpen):
				s.state = splitThink
				s.pending = strings.TrimLeft(lead[len(thinkOpen):], " \t\r\n")
			case strings.HasPrefix(thinkOpen, lead):
				return out // all whitespace so far, or part of the tag
			default:
				s.state = splitText
			}

		case splitThink:
			if i := strings.Index(s.pending, thinkClose); i >= 0 {
				out = appendSegment(out, true, strings.TrimRight(s.pending[:i], " \t\r\n"))
				s.pending = s.pending[i+len(thinkClose):]
				s.state = splitText
				s.trim = true
				continue
			}
			keep := partialSuffix(s.pending, thinkClose)
			out = appendSegment(out, true, s.pending[:len(s.pending)-keep])
			s.pending = s.pending[len(s.pending)-keep:]
			return out

		case splitText:
			text := s.pending
			if s.trim {
				text = strings.TrimLeft(text, " \t\r\n")
				if text == "" {
					s.pending = ""
					return out
				}
				s.trim = false
			}
			s.pending = ""
			out = appendSegment(out, false, text)
		}
	}
	return out
}

// flush returns what was held back, once the content has ended.
func (s *thinkSplitter) flush() []segment {
	rest := s.pending
	s.pending = ""
	switch s.state {
	case splitThink:
		return appendSegment(nil, true, strings.TrimRight(rest, " \t\r\n"))
	case splitDetect:
		if strings.TrimSpace(rest) == "" {
			return nil
		}
	}
	return appendSegment(nil, false, rest)
}

func appendSegment(out []segment, reasoning bool, text string) []segment {
	if text == "" {
		return out
	}
	return append(out, segment{reasoning: reasoning, text: text})
}

// partialSuffix is the length of the longest end of s that begins tag.
func partialSuffix(s, tag string) int {
	for n := min(len(s), len(tag)-1); n > 0; n-- {
		if strings.HasSuffix(s, tag[:n]) {
			return n
		}
	}
	return 0
}
