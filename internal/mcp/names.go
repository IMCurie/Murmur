package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

const (
	maxQualifiedToolNameLen = 64
	toolHashSuffixLen       = 8
)

func QualifyToolName(serverID domain.ServerID, toolName string) string {
	cleanServer := sanitizeToolSegment(string(serverID), "server")
	cleanTool := sanitizeToolSegment(toolName, "tool")
	candidate := "mcp__" + cleanServer + "__" + cleanTool
	if len(candidate) <= maxQualifiedToolNameLen {
		return candidate
	}
	return qualifyWithHash(candidate, serverID, toolName)
}

func qualifyWithHash(candidate string, serverID domain.ServerID, toolName string) string {
	sum := sha256.Sum256([]byte(string(serverID) + "\x00" + toolName))
	suffix := "_" + hex.EncodeToString(sum[:])[:toolHashSuffixLen]
	maxPrefix := maxQualifiedToolNameLen - len(suffix)
	if len(candidate) > maxPrefix {
		candidate = candidate[:maxPrefix]
	}
	return candidate + suffix
}

func sanitizeToolSegment(raw, fallback string) string {
	if raw == "" {
		return fallback
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-'
		if isValid {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

type toolTarget struct {
	serverID domain.ServerID
	toolName string
}

type toolCatalog struct {
	tools       []ToolInfo
	byQualified map[string]toolTarget
}

func buildToolCatalog(raw []ToolInfo) *toolCatalog {
	if len(raw) == 0 {
		return &toolCatalog{
			byQualified: make(map[string]toolTarget),
		}
	}

	sorted := make([]ToolInfo, len(raw))
	copy(sorted, raw)
	slices.SortFunc(sorted, func(a, b ToolInfo) int {
		if c := strings.Compare(string(a.ServerID), string(b.ServerID)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})

	counts := make(map[string]int, len(sorted))
	candidates := make([]string, len(sorted))
	for i, t := range sorted {
		q := QualifyToolName(t.ServerID, t.Name)
		candidates[i] = q
		counts[q]++
	}

	byQualified := make(map[string]toolTarget, len(sorted))
	for i := range sorted {
		q := candidates[i]
		if counts[q] > 1 {
			q = qualifyWithHash(q, sorted[i].ServerID, sorted[i].Name)
		}
		sorted[i].QualifiedName = q
		byQualified[q] = toolTarget{
			serverID: sorted[i].ServerID,
			toolName: sorted[i].Name,
		}
	}

	return &toolCatalog{
		tools:       sorted,
		byQualified: byQualified,
	}
}
