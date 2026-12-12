package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/IMCurie/ai-chatbot/internal/domain"
)

// MaxSecretSize matches mygo.MaxSecretSize (2560 bytes).
const (
	MaxSecretSize = 2560
	maxKeyLen     = 256
)

var (
	ErrNotFound   = errors.New("secret not found")
	ErrTooLarge   = errors.New("secret exceeds maximum size")
	ErrInvalidKey = errors.New("invalid secret key")
)

type Store interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
	Has(key string) (bool, error)
}

func ProviderKey(id domain.ProviderID) string {
	return "provider:" + string(id)
}

func SearchKey(backend string) string {
	return "search:" + backend
}

func MCPOAuthKey(id domain.ServerID) string {
	return "mcp:oauth:" + string(id)
}

func MasterEncryptionKey() string {
	return "master:encryption-key"
}

func ValidateKey(key string) error {
	switch {
	case key == "":
		return fmt.Errorf("%w: empty key", ErrInvalidKey)
	case len(key) > maxKeyLen:
		return fmt.Errorf("%w: length %d exceeds %d", ErrInvalidKey, len(key), maxKeyLen)
	case strings.ContainsRune(key, 0):
		return fmt.Errorf("%w: contains NUL byte", ErrInvalidKey)
	default:
		return nil
	}
}

type MemoryStore struct {
	mu    sync.RWMutex
	items map[string][]byte
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		items: make(map[string][]byte),
	}
}

func (s *MemoryStore) Get(key string) ([]byte, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	s.mu.RLock()
	v, ok := s.items[key]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrNotFound
	}
	return bytes.Clone(v), nil
}

func (s *MemoryStore) Set(key string, value []byte) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	if len(value) > MaxSecretSize {
		return fmt.Errorf("%w: %d > %d", ErrTooLarge, len(value), MaxSecretSize)
	}
	s.mu.Lock()
	s.items[key] = bytes.Clone(value)
	s.mu.Unlock()
	return nil
}

func (s *MemoryStore) Delete(key string) error {
	if err := ValidateKey(key); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.items, key)
	s.mu.Unlock()
	return nil
}

func (s *MemoryStore) Has(key string) (bool, error) {
	if err := ValidateKey(key); err != nil {
		return false, err
	}
	s.mu.RLock()
	_, ok := s.items[key]
	s.mu.RUnlock()
	return ok, nil
}
