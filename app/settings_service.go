package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
)

var supportedSearchBackends = []string{"tavily", "exa", "brave"}

// accentPresets are the accent names the app draws; web/src/ui/accent.ts
// holds their colors.
var accentPresets = []string{"amber", "blue", "green", "pink", "orange", "purple", "black", "system"}

// normalizeAccent lowercases an accent setting and accepts a preset's name, a
// "#rrggbb" color or empty for the default.
func normalizeAccent(raw string) (string, error) {
	accent := strings.ToLower(strings.TrimSpace(raw))
	if accent == "" || slices.Contains(accentPresets, accent) || isHexColor(accent) {
		return accent, nil
	}
	return "", fmt.Errorf("settings: unsupported accent %q", raw)
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

type SettingsResponse struct {
	Settings            domain.AppSettings `json:"settings"`
	SearchKeyConfigured map[string]bool    `json:"searchKeyConfigured"`
}

type UpdateSettingsInput struct {
	Settings      domain.AppSettings `json:"settings"`
	SearchAPIKeys map[string]string  `json:"searchApiKeys,omitempty"`
}

type SettingsService struct {
	rt *Runtime
}

func (s *SettingsService) Get(ctx context.Context) (SettingsResponse, error) {
	cfg, err := s.rt.store.GetAppSettings(ctx)
	if err != nil {
		return SettingsResponse{}, err
	}
	configured, err := s.searchKeyStatus()
	if err != nil {
		return SettingsResponse{}, err
	}
	return SettingsResponse{
		Settings:            cfg,
		SearchKeyConfigured: configured,
	}, nil
}

func (s *SettingsService) Update(ctx context.Context, input UpdateSettingsInput) (SettingsResponse, error) {
	prev, err := s.rt.store.GetAppSettings(ctx)
	if err != nil {
		return SettingsResponse{}, err
	}

	next := input.Settings
	if next.MaxSteps <= 0 {
		next.MaxSteps = domain.DefaultAppSettings().MaxSteps
	}
	if next.MaxSteps > 100 {
		next.MaxSteps = 100
	}

	next.SearchBackend = strings.ToLower(strings.TrimSpace(next.SearchBackend))
	if next.SearchBackend != "" && !slices.Contains(supportedSearchBackends, next.SearchBackend) {
		return SettingsResponse{}, fmt.Errorf("settings: unsupported search backend %q", input.Settings.SearchBackend)
	}

	accent, err := normalizeAccent(next.Accent)
	if err != nil {
		return SettingsResponse{}, err
	}
	next.Accent = accent

	if next.DefaultModel != nil {
		if err := next.DefaultModel.Provider.Validate(); err != nil {
			return SettingsResponse{}, fmt.Errorf("settings: invalid default model provider: %w", err)
		}
		if strings.TrimSpace(next.DefaultModel.Model) == "" {
			return SettingsResponse{}, fmt.Errorf("settings: default model id is required")
		}
	}
	if next.TitleModel != nil {
		if err := next.TitleModel.Provider.Validate(); err != nil {
			return SettingsResponse{}, fmt.Errorf("settings: invalid title model provider: %w", err)
		}
		if strings.TrimSpace(next.TitleModel.Model) == "" {
			return SettingsResponse{}, fmt.Errorf("settings: title model id is required")
		}
	}

	for backend, rawKey := range input.SearchAPIKeys {
		b := strings.ToLower(strings.TrimSpace(backend))
		if !slices.Contains(supportedSearchBackends, b) {
			return SettingsResponse{}, fmt.Errorf("settings: unsupported search key backend %q", backend)
		}
		keyName := secrets.SearchKey(b)
		trimmed := strings.TrimSpace(rawKey)
		if trimmed == "" {
			if err := s.rt.secrets.Delete(keyName); err != nil && !errors.Is(err, secrets.ErrNotFound) {
				return SettingsResponse{}, err
			}
		} else {
			if err := s.rt.secrets.Set(keyName, []byte(trimmed)); err != nil {
				return SettingsResponse{}, err
			}
		}
	}

	if err := s.rt.store.SaveAppSettings(ctx, next); err != nil {
		return SettingsResponse{}, err
	}
	s.rt.broadcastSettingsChanged()

	if !slices.Equal(prev.LinkedSkillDirs, next.LinkedSkillDirs) {
		s.rt.skills.SetLinkedDirs(next.LinkedSkillDirs)
		_, _ = s.rt.rescanSkills(ctx)
		_ = s.rt.syncSkillWatchers(ctx)
		s.rt.broadcastSkillsChanged()
	}

	return s.Get(ctx)
}

func (s *SettingsService) OpenSettingsWindow() error {
	s.rt.hookMu.RLock()
	fn := s.rt.onOpenSettings
	s.rt.hookMu.RUnlock()
	if fn != nil {
		fn()
	}
	return nil
}

func (s *SettingsService) searchKeyStatus() (map[string]bool, error) {
	status := make(map[string]bool, len(supportedSearchBackends))
	for _, b := range supportedSearchBackends {
		has, err := s.rt.secrets.Has(secrets.SearchKey(b))
		if err != nil {
			return nil, err
		}
		status[b] = has
	}
	return status, nil
}
