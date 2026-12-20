package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
)

type ProviderDTO struct {
	ID      domain.ProviderID   `json:"id"`
	Kind    domain.ProviderKind `json:"kind"`
	Name    string              `json:"name"`
	BaseURL string              `json:"baseURL,omitempty"`
	Headers map[string]string   `json:"headers,omitempty"`
	HasKey  bool                `json:"hasKey"`
}

type SaveProviderInput struct {
	ID      string            `json:"id"`
	Kind    string            `json:"kind"`
	Name    string            `json:"name"`
	BaseURL string            `json:"baseURL,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	APIKey  *string           `json:"apiKey,omitempty"`
}

// autoEnableModelLimit is the largest first fetch whose models are all enabled.
const autoEnableModelLimit = 20

type ProviderService struct {
	rt *Runtime
}

func (s *ProviderService) List(ctx context.Context) ([]ProviderDTO, error) {
	configs, err := s.rt.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProviderDTO, 0, len(configs))
	for _, cfg := range configs {
		hasKey, err := s.hasKey(cfg.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, ProviderDTO{
			ID:      cfg.ID,
			Kind:    cfg.Kind,
			Name:    cfg.Name,
			BaseURL: cfg.BaseURL,
			Headers: cfg.Headers,
			HasKey:  hasKey,
		})
	}
	return out, nil
}

func (s *ProviderService) Save(ctx context.Context, input SaveProviderInput) (ProviderDTO, error) {
	pid, err := domain.ParseProviderID(strings.TrimSpace(input.ID))
	if err != nil {
		return ProviderDTO{}, err
	}
	kind := domain.ProviderKind(strings.TrimSpace(input.Kind))
	if !kind.Valid() {
		return ProviderDTO{}, fmt.Errorf("provider: invalid kind %q", input.Kind)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return ProviderDTO{}, errors.New("provider: name is required")
	}
	baseURL := strings.TrimSpace(input.BaseURL)
	if baseURL != "" {
		if err := validateProviderBaseURL(baseURL); err != nil {
			return ProviderDTO{}, err
		}
	}

	cfg := domain.ProviderConfig{
		ID:      pid,
		Kind:    kind,
		Name:    name,
		BaseURL: baseURL,
		Headers: input.Headers,
	}
	if err := s.rt.store.SaveProvider(ctx, cfg); err != nil {
		return ProviderDTO{}, err
	}

	if input.APIKey != nil {
		keyName := secrets.ProviderKey(pid)
		trimmed := strings.TrimSpace(*input.APIKey)
		if trimmed == "" {
			if err := s.rt.secrets.Delete(keyName); err != nil && !errors.Is(err, secrets.ErrNotFound) {
				return ProviderDTO{}, err
			}
		} else {
			if err := s.rt.secrets.Set(keyName, []byte(trimmed)); err != nil {
				return ProviderDTO{}, err
			}
		}
	}

	hasKey, err := s.hasKey(pid)
	if err != nil {
		return ProviderDTO{}, err
	}
	return ProviderDTO{
		ID:      cfg.ID,
		Kind:    cfg.Kind,
		Name:    cfg.Name,
		BaseURL: cfg.BaseURL,
		Headers: cfg.Headers,
		HasKey:  hasKey,
	}, nil
}

func (s *ProviderService) Delete(ctx context.Context, id string) error {
	pid, err := domain.ParseProviderID(strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if err := s.rt.secrets.Delete(secrets.ProviderKey(pid)); err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return err
	}
	if err := s.rt.store.DeleteProvider(ctx, pid); err != nil {
		return err
	}
	s.rt.broadcastModelsChanged(string(pid))
	return nil
}

func (s *ProviderService) Validate(ctx context.Context, id string) error {
	pid, err := domain.ParseProviderID(strings.TrimSpace(id))
	if err != nil {
		return err
	}
	cfg, apiKey, err := s.loadProviderWithKey(ctx, pid)
	if err != nil {
		return err
	}
	adapter, err := s.rt.newAdapter(cfg, apiKey)
	if err != nil {
		return err
	}
	return adapter.Validate(ctx)
}

func (s *ProviderService) ListModels(ctx context.Context, id string, refresh bool) ([]domain.ModelInfo, error) {
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		if refresh {
			return nil, errors.New("provider: id is required when refreshing models")
		}
		models, err := s.rt.store.ListModels(ctx, "")
		if err != nil {
			return nil, err
		}
		if models == nil {
			return []domain.ModelInfo{}, nil
		}
		return models, nil
	}

	pid, err := domain.ParseProviderID(trimmedID)
	if err != nil {
		return nil, err
	}
	if !refresh {
		models, err := s.rt.store.ListModels(ctx, pid)
		if err != nil {
			return nil, err
		}
		if models == nil {
			return []domain.ModelInfo{}, nil
		}
		return models, nil
	}

	cfg, apiKey, err := s.loadProviderWithKey(ctx, pid)
	if err != nil {
		return nil, err
	}
	adapter, err := s.rt.newAdapter(cfg, apiKey)
	if err != nil {
		return nil, err
	}
	fetched, err := adapter.ListModels(ctx)
	if err != nil {
		return nil, err
	}

	existing, err := s.rt.store.ListModels(ctx, pid)
	if err != nil {
		return nil, err
	}
	existingEnabled := make(map[string]bool, len(existing))
	knownToReason := make(map[string]bool, len(existing))
	for _, m := range existing {
		existingEnabled[m.Ref.Model] = m.Enabled
		knownToReason[m.Ref.Model] = m.Caps.Reasoning
	}
	// Known models keep their flag. New models start enabled only on a
	// provider's first fetch of a short list; aggregators like OpenRouter
	// return hundreds, and enabling them all floods the model picker.
	enableNew := len(existing) == 0 && len(fetched) <= autoEnableModelLimit
	for i := range fetched {
		fetched[i].Ref.Provider = pid
		// A model seen thinking stays one that thinks, whatever its listing says.
		if knownToReason[fetched[i].Ref.Model] {
			fetched[i].Caps.Reasoning = true
		}
		if prev, ok := existingEnabled[fetched[i].Ref.Model]; ok {
			fetched[i].Enabled = prev
		} else {
			fetched[i].Enabled = enableNew
		}
	}

	if err := s.rt.store.UpsertModels(ctx, pid, fetched); err != nil {
		return nil, err
	}
	s.rt.broadcastModelsChanged(string(pid))

	models, err := s.rt.store.ListModels(ctx, pid)
	if err != nil {
		return nil, err
	}
	if models == nil {
		return []domain.ModelInfo{}, nil
	}
	return models, nil
}

func (s *ProviderService) SetModelEnabled(ctx context.Context, providerID, modelID string, enabled bool) error {
	pid, err := domain.ParseProviderID(strings.TrimSpace(providerID))
	if err != nil {
		return err
	}
	mid := strings.TrimSpace(modelID)
	if mid == "" {
		return errors.New("provider: model id is required")
	}
	if err := s.rt.store.SetModelEnabled(ctx, domain.ModelRef{Provider: pid, Model: mid}, enabled); err != nil {
		return err
	}
	s.rt.broadcastModelsChanged(string(pid))
	return nil
}

// SetModelsEnabled enables or disables many models of one provider at once.
func (s *ProviderService) SetModelsEnabled(ctx context.Context, providerID string, modelIDs []string, enabled bool) error {
	pid, err := domain.ParseProviderID(strings.TrimSpace(providerID))
	if err != nil {
		return err
	}
	if len(modelIDs) == 0 {
		return nil
	}
	if err := s.rt.store.SetModelsEnabled(ctx, pid, modelIDs, enabled); err != nil {
		return err
	}
	s.rt.broadcastModelsChanged(string(pid))
	return nil
}

func (s *ProviderService) hasKey(pid domain.ProviderID) (bool, error) {
	if s.rt.secrets == nil {
		return false, nil
	}
	return s.rt.secrets.Has(secrets.ProviderKey(pid))
}

func (s *ProviderService) loadProviderWithKey(ctx context.Context, pid domain.ProviderID) (domain.ProviderConfig, string, error) {
	cfg, err := s.rt.store.GetProvider(ctx, pid)
	if err != nil {
		return domain.ProviderConfig{}, "", err
	}
	var apiKey string
	if s.rt.secrets != nil {
		raw, err := s.rt.secrets.Get(secrets.ProviderKey(pid))
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return domain.ProviderConfig{}, "", err
		}
		apiKey = strings.TrimSpace(string(raw))
	}
	return cfg, apiKey, nil
}

func validateProviderBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("provider: invalid base URL %q", raw)
	}
	return nil
}
