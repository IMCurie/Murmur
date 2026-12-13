package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

var ErrWorkspacePathEscape = errors.New("workspace: path escapes conversation workspace")

type WorkspaceService struct {
	rt *Runtime
}

func (s *WorkspaceService) OpenFile(conversationID, relPath string) error {
	resolved, err := resolveWorkspaceFilePath(s.rt.dataDir, conversationID, relPath)
	if err != nil {
		return err
	}
	return s.rt.openPath(resolved)
}

func (s *WorkspaceService) RevealFile(conversationID, relPath string) error {
	resolved, err := resolveWorkspaceFilePath(s.rt.dataDir, conversationID, relPath)
	if err != nil {
		return err
	}
	s.rt.showItemInFolder(resolved)
	return nil
}

func resolveWorkspaceFilePath(dataDir, rawConvID, relPath string) (string, error) {
	convID, err := domain.ParseConversationID(strings.TrimSpace(rawConvID))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(dataDir) == "" {
		return "", errors.New("workspace: data directory not configured")
	}
	if strings.TrimSpace(relPath) == "" {
		return "", fmt.Errorf("%w: empty path", ErrWorkspacePathEscape)
	}
	if strings.ContainsRune(relPath, 0) {
		return "", fmt.Errorf("%w: path contains NUL byte", ErrWorkspacePathEscape)
	}
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, `\`) {
		return "", fmt.Errorf("%w: absolute path not allowed", ErrWorkspacePathEscape)
	}

	cleaned := filepath.Clean(relPath)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: traversal path not allowed", ErrWorkspacePathEscape)
	}

	wsDir := filepath.Join(dataDir, "workspaces", string(convID))
	realWS, err := filepath.EvalSymlinks(wsDir)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve workspace dir: %w", err)
	}

	candidate := filepath.Join(realWS, cleaned)
	realTarget, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve file: %w", err)
	}

	rel, err := filepath.Rel(realWS, realTarget)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrWorkspacePathEscape, err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: resolved path outside workspace", ErrWorkspacePathEscape)
	}
	return realTarget, nil
}
