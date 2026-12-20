package app

import (
	"bytes"
	"errors"
	"fmt"
	"sync"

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

// keychain is the part of mygo.SecretsModule the adapter uses.
type keychain interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
}

// SecretsAdapter keeps secrets in the system keychain and remembers each one
// it has read for the life of the process. Every keychain read can ask the
// user for leave when the app's signature is not one the item trusts, as a
// development build's ad hoc one never is; with the copy, a key is read once
// a launch instead of once a request.
type SecretsAdapter struct {
	module keychain

	mu    sync.Mutex
	cache map[string][]byte
}

var _ secrets.Store = (*SecretsAdapter)(nil)

func NewSecretsAdapter(module mygo.SecretsModule) *SecretsAdapter {
	return newSecretsAdapter(module)
}

func newSecretsAdapter(k keychain) *SecretsAdapter {
	return &SecretsAdapter{module: k, cache: make(map[string][]byte)}
}

func (s *SecretsAdapter) Get(key string) ([]byte, error) {
	if err := secrets.ValidateKey(key); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.cache[key]; ok {
		return bytes.Clone(v), nil
	}
	v, err := s.module.Get(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, secrets.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.cache[key] = bytes.Clone(v)
	return v, nil
}

func (s *SecretsAdapter) Set(key string, value []byte) error {
	if err := secrets.ValidateKey(key); err != nil {
		return err
	}
	if len(value) > secrets.MaxSecretSize {
		return fmt.Errorf("%w: %d > %d", secrets.ErrTooLarge, len(value), secrets.MaxSecretSize)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, key)
	if err := s.module.Set(key, value); err != nil {
		return err
	}
	s.cache[key] = bytes.Clone(value)
	return nil
}

func (s *SecretsAdapter) Delete(key string) error {
	if err := secrets.ValidateKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, key)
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
