package openaichat

import (
	"reflect"
	"testing"
)

// split feeds the deltas through one splitter and joins what comes out by kind,
// in order, so tests read the same however the deltas fall.
func split(deltas ...string) []segment {
	var s thinkSplitter
	var all []segment
	for _, d := range deltas {
		all = append(all, s.feed(d)...)
	}
	all = append(all, s.flush()...)
	var out []segment
	for _, seg := range all {
		if n := len(out); n > 0 && out[n-1].reasoning == seg.reasoning {
			out[n-1].text += seg.text
			continue
		}
		out = append(out, seg)
	}
	return out
}

func TestThinkSplitter(t *testing.T) {
	think := func(s string) segment { return segment{reasoning: true, text: s} }
	text := func(s string) segment { return segment{text: s} }
	cases := []struct {
		name   string
		deltas []string
		want   []segment
	}{
		{"whole", []string{"<think>\nPlan it.\n</think>\n\nHere it is."}, []segment{think("Plan it."), text("Here it is.")}},
		{"tags split across deltas", []string{"\n<thi", "nk>Pl", "an it.</th", "ink>", "\n\n", "Here", " it is."}, []segment{think("Plan it."), text("Here it is.")}},
		{"no tag", []string{"Hello ", "there"}, []segment{text("Hello there")}},
		{"a tag later is just text", []string{"Use ", "<think> tags"}, []segment{text("Use <think> tags")}},
		{"looks like a tag, isn't", []string{"<", "div>hi</div>"}, []segment{text("<div>hi</div>")}},
		{"a closing look-alike inside thinking", []string{"<think>a </t", "able> b</think>ok"}, []segment{think("a </table> b"), text("ok")}},
		{"cut off while thinking", []string{"<think>still going</thi"}, []segment{think("still going</thi")}},
		{"empty thinking", []string{"<think>\n\n</think>\n\nHi"}, []segment{text("Hi")}},
		{"only whitespace", []string{"\n", "  "}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := split(tc.deltas...); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
