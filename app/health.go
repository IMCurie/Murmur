package app

import (
	"errors"
	"fmt"

	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/egoist/mygo"
)

type HealthStatus struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

type HealthService struct {
	version string
}

func NewHealthService(version string) *HealthService {
	if version == "" {
		version = "0.1.0-dev"
	}
	return &HealthService{version: version}
}

func (h *HealthService) Check() HealthStatus {
	return HealthStatus{
		Status:  "ok",
		Version: h.version,
	}
}

type SecretsAdapter struct {
	module mygo.SecretsModule
}

var _ secrets.Store = (*SecretsAdapter)(nil)

func NewSecretsAdapter(module mygo.SecretsModule) *SecretsAdapter {
	return &SecretsAdapter{module: module}
}

func (s *SecretsAdapter) Get(key string) ([]byte, error) {
	if err := secrets.ValidateKey(key); err != nil {
		return nil, err
	}
	v, err := s.module.Get(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, secrets.ErrNotFound
	}
	return v, err
}

func (s *SecretsAdapter) Set(key string, value []byte) error {
	if err := secrets.ValidateKey(key); err != nil {
		return err
	}
	if len(value) > secrets.MaxSecretSize {
		return fmt.Errorf("%w: %d > %d", secrets.ErrTooLarge, len(value), secrets.MaxSecretSize)
	}
	return s.module.Set(key, value)
}

func (s *SecretsAdapter) Delete(key string) error {
	if err := secrets.ValidateKey(key); err != nil {
		return err
	}
	return s.module.Delete(key)
}

func (s *SecretsAdapter) Has(key string) (bool, error) {
	_, err := s.Get(key)
	if errors.Is(err, secrets.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
