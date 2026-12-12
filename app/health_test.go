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
