package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestKeyHelpers(t *testing.T) {
	if got := ProviderKey("anthropic"); got != "provider:anthropic" {
		t.Errorf("ProviderKey = %q", got)
	}
	if got := SearchKey("tavily"); got != "search:tavily" {
		t.Errorf("SearchKey = %q", got)
	}
	if got := MCPOAuthKey("github"); got != "mcp:oauth:github" {
		t.Errorf("MCPOAuthKey = %q", got)
	}
	if got := MasterEncryptionKey(); got != "master:encryption-key" {
		t.Errorf("MasterEncryptionKey = %q", got)
	}
}

func TestMemoryStoreCRUDAndLimits(t *testing.T) {
	s := NewMemoryStore()
	key := ProviderKey("openai")

	if has, err := s.Has(key); err != nil || has {
		t.Fatalf("Has before Set = (%v, %v), want (false, nil)", has, err)
	}
	if _, err := s.Get(key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get missing = %v, want ErrNotFound", err)
	}

	val := []byte("sk-test-123")
	if err := s.Set(key, val); err != nil {
		t.Fatalf("Set: %v", err)
	}
	val[0] = 'X'

	got, err := s.Get(key)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got) != "sk-test-123" {
		t.Fatalf("stored slice mutated or wrong: %q", got)
	}
	got[0] = 'Y'
	got2, _ := s.Get(key)
	if string(got2) != "sk-test-123" {
		t.Fatalf("returned slice aliases storage: %q", got2)
	}

	if has, err := s.Has(key); err != nil || !has {
		t.Fatalf("Has after Set = (%v, %v), want (true, nil)", has, err)
	}

	exact := bytes.Repeat([]byte("a"), MaxSecretSize)
	if err := s.Set("max", exact); err != nil {
		t.Fatalf("Set MaxSecretSize failed: %v", err)
	}
	tooBig := bytes.Repeat([]byte("a"), MaxSecretSize+1)
	if err := s.Set("too-big", tooBig); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Set MaxSecretSize+1 = %v, want ErrTooLarge", err)
	}

	if err := s.Set("", []byte("v")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Set empty key = %v, want ErrInvalidKey", err)
	}
	if err := s.Set("a\x00b", []byte("v")); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Set NUL key = %v, want ErrInvalidKey", err)
	}

	if err := s.Delete(key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := s.Delete(key); err != nil {
		t.Fatalf("Delete idempotent failed: %v", err)
	}
	if has, err := s.Has(key); err != nil || has {
		t.Fatalf("Has after Delete = (%v, %v), want (false, nil)", has, err)
	}
}

func TestMemoryStoreConcurrent(t *testing.T) {
	s := NewMemoryStore()
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("k:%d", id)
			for range 50 {
				_ = s.Set(key, []byte("secret"))
				_, _ = s.Get(key)
				_, _ = s.Has(key)
				_ = s.Delete(key)
			}
		}(i)
	}
	wg.Wait()
}
