package tools

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

const MaxOutputBytes = 100 * 1024

func TruncateString(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 {
		maxBytes = MaxOutputBytes
	}
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	notice := fmt.Sprintf("\n...[truncated: output exceeded %d bytes]", maxBytes)
	return s[:cut] + notice, true
}

func TruncateOutput(raw json.RawMessage, maxBytes int) (json.RawMessage, bool) {
	if maxBytes <= 0 {
		maxBytes = MaxOutputBytes
	}
	if len(raw) <= maxBytes {
		return raw, false
	}
	notice := fmt.Sprintf("output exceeded %d bytes and was truncated", maxBytes)
	previewLimit := maxBytes - len(notice) - 128
	if previewLimit < 64 {
		previewLimit = 64
	}
	preview, _ := TruncateString(string(raw), previewLimit)
	wrapped, err := json.Marshal(struct {
		Truncated bool   `json:"truncated"`
		Notice    string `json:"notice"`
		Output    string `json:"output"`
	}{
		Truncated: true,
		Notice:    notice,
		Output:    preview,
	})
	if err != nil {
		return json.RawMessage(`{"truncated":true}`), true
	}
	return wrapped, true
}
