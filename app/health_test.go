package app

import (
	"bytes"
	"errors"
	"testing"

	"github.com/IMCurie/ai-chatbot/internal/secrets"
	"github.com/egoist/mygo"
)

func TestHealthServiceCheck(t *testing.T) {
	svc := NewHealthService("1.2.3")
	got := svc.Check()
	if got.Status != "ok" || got.Version != "1.2.3" {
		t.Fatalf("Check() = %+v, want {ok 1.2.3}", got)
	}

	def := NewHealthService("")
	if def.Check().Version == "" {
		t.Fatalf("expected default version when empty")
	}
}

func TestSecretsAdapterValidation(t *testing.T) {
	adapter := NewSecretsAdapter(mygo.Secrets)
	if err := adapter.Set("", []byte("v")); !errors.Is(err, secrets.ErrInvalidKey) {
		t.Fatalf("Set empty key = %v, want ErrInvalidKey", err)
	}
	tooLarge := bytes.Repeat([]byte("a"), secrets.MaxSecretSize+1)
	if err := adapter.Set("provider:test", tooLarge); !errors.Is(err, secrets.ErrTooLarge) {
		t.Fatalf("Set oversized = %v, want ErrTooLarge", err)
	}
}

type countingKeychain struct {
	items map[string][]byte
	reads int
}

func (k *countingKeychain) Get(key string) ([]byte, error) {
	k.reads++
	v, ok := k.items[key]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return v, nil
}

func (k *countingKeychain) Set(key string, value []byte) error {
	k.items[key] = bytes.Clone(value)
	return nil
}

func (k *countingKeychain) Delete(key string) error {
	delete(k.items, key)
	return nil
}

func TestSecretsAdapterReadsEachKeyOnceAndFollowsChanges(t *testing.T) {
	kc := &countingKeychain{items: map[string][]byte{"provider:openrouter": []byte("sk-1")}}
	adapter := newSecretsAdapter(kc)

	for range 3 {
		v, err := adapter.Get("provider:openrouter")
		if err != nil || string(v) != "sk-1" {
			t.Fatalf("Get = %q, %v", v, err)
		}
	}
	if kc.reads != 1 {
		t.Fatalf("the keychain should be read once a launch, got %d reads", kc.reads)
	}

	v, _ := adapter.Get("provider:openrouter")
	v[0] = 'X'
	if again, _ := adapter.Get("provider:openrouter"); string(again) != "sk-1" {
		t.Fatalf("a caller changing its copy must not change the cache: %q", again)
	}

	if err := adapter.Set("provider:openrouter", []byte("sk-2")); err != nil {
		t.Fatal(err)
	}
	if v, _ := adapter.Get("provider:openrouter"); string(v) != "sk-2" {
		t.Fatalf("after Set, Get = %q, want sk-2", v)
	}
	if err := adapter.Delete("provider:openrouter"); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.Get("provider:openrouter"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("after Delete, Get err = %v, want ErrNotFound", err)
	}
	if has, _ := adapter.Has("search:tavily"); has {
		t.Fatalf("a key never set is not there")
	}
}
