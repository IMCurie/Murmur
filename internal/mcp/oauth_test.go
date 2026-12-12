package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
)

type memoryBlobStore struct {
	mu    sync.RWMutex
	blobs map[string][]byte
}

func newMemoryBlobStore() *memoryBlobStore {
	return &memoryBlobStore{blobs: make(map[string][]byte)}
}

func (b *memoryBlobStore) GetBlob(key string) ([]byte, error) {
	b.mu.RLock()
	v, ok := b.blobs[key]
	b.mu.RUnlock()
	if !ok {
		return nil, ErrBlobNotFound
	}
	return bytes.Clone(v), nil
}

func (b *memoryBlobStore) SetBlob(key string, value []byte) error {
	b.mu.Lock()
	b.blobs[key] = bytes.Clone(value)
	b.mu.Unlock()
	return nil
}

func (b *memoryBlobStore) DeleteBlob(key string) error {
	b.mu.Lock()
	delete(b.blobs, key)
	b.mu.Unlock()
	return nil
}

func TestTokenStoreSmallAndEncryptedBlobFallback(t *testing.T) {
	sec := secrets.NewMemoryStore()
	blobs := newMemoryBlobStore()
	store := NewTokenStore(sec, blobs)

	const srvID domain.ServerID = "remote-oauth"
	secretKey := secrets.MCPOAuthKey(srvID)

	small := OAuthToken{
		AccessToken:  "small-access-token",
		TokenType:    "Bearer",
		RefreshToken: "small-refresh",
		Scope:        "tools:read",
		Expiry:       time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	if err := store.Save(srvID, small); err != nil {
		t.Fatalf("Save small token: %v", err)
	}
	if _, err := blobs.GetBlob(secretKey); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("small token should not write to blob store, got err=%v", err)
	}
	gotSmall, err := store.Load(srvID)
	if err != nil {
		t.Fatalf("Load small token: %v", err)
	}
	if gotSmall.AccessToken != small.AccessToken || gotSmall.RefreshToken != small.RefreshToken || !gotSmall.Expiry.Equal(small.Expiry) {
		t.Fatalf("loaded small token mismatch: %+v", gotSmall)
	}

	largeAccess := strings.Repeat("jwt-segment.", 260)
	large := OAuthToken{
		AccessToken:  largeAccess,
		TokenType:    "Bearer",
		RefreshToken: strings.Repeat("r", 300),
		Scope:        "tools:read tools:write",
		ClientID:     "client-123",
	}
	if err := store.Save(srvID, large); err != nil {
		t.Fatalf("Save large token: %v", err)
	}

	masterKey, err := sec.Get(secrets.MasterEncryptionKey())
	if err != nil || len(masterKey) != 32 {
		t.Fatalf("expected 32-byte master key in secret store, len=%d err=%v", len(masterKey), err)
	}
	ciphertext, err := blobs.GetBlob(secretKey)
	if err != nil {
		t.Fatalf("expected encrypted ciphertext in blob store: %v", err)
	}
	if bytes.Contains(ciphertext, []byte(largeAccess[:64])) {
		t.Fatalf("blob store contains plaintext token data")
	}

	gotLarge, err := store.Load(srvID)
	if err != nil {
		t.Fatalf("Load large token: %v", err)
	}
	if gotLarge.AccessToken != large.AccessToken || gotLarge.RefreshToken != large.RefreshToken || gotLarge.ClientID != large.ClientID {
		t.Fatalf("loaded large token mismatch")
	}

	tampered := bytes.Clone(ciphertext)
	tampered[len(tampered)-1] ^= 0xff
	if err := blobs.SetBlob(secretKey, tampered); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(srvID); err == nil {
		t.Fatalf("expected decryption error on tampered ciphertext")
	}

	const otherID domain.ServerID = "other-server"
	otherKey := secrets.MCPOAuthKey(otherID)
	ptr, err := sec.Get(secretKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.Set(otherKey, ptr); err != nil {
		t.Fatal(err)
	}
	if err := blobs.SetBlob(otherKey, ciphertext); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(otherID); err == nil {
		t.Fatalf("expected AAD mismatch when ciphertext is copied to another server key")
	}

	if err := store.Save(srvID, small); err != nil {
		t.Fatalf("Save small token after large: %v", err)
	}
	if _, err := blobs.GetBlob(secretKey); !errors.Is(err, ErrBlobNotFound) {
		t.Fatalf("saving small token should delete stale blob, got err=%v", err)
	}

	if err := store.Delete(srvID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Load(srvID); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestOAuthPKCEFlowEndToEnd(t *testing.T) {
	cases := []struct {
		name        string
		accessToken string
		expectBlob  bool
	}{
		{
			name:        "small_token_direct_secrets",
			accessToken: "mcp-access-token-small",
			expectBlob:  false,
		},
		{
			name:        "large_token_encrypted_blob",
			accessToken: "mcp-large-" + strings.Repeat("x", 3200),
			expectBlob:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const (
				serverID    domain.ServerID = "oauth-demo"
				redirectURI                 = "chatbot://oauth/callback"
				authCode                    = "code-xyz-789"
				clientID                    = "registered-client-1"
			)

			var (
				mu                sync.Mutex
				expectedChallenge string
				tokenExchangeHits int
			)

			mcpServer := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "oauth-mcp", Version: "1.0.0"}, nil)
			mcpServer.AddTool(&sdkmcp.Tool{
				Name:        "whoami",
				Description: "Returns authenticated status",
				InputSchema: json.RawMessage(`{"type":"object"}`),
			}, func(_ context.Context, _ *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
				return &sdkmcp.CallToolResult{
					Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "authenticated-ok"}},
				}, nil
			})
			mcpHandler := sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
				return mcpServer
			}, nil)

			var ts *httptest.Server
			mux := http.NewServeMux()
			mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"resource":              ts.URL + "/mcp",
					"authorization_servers": []string{ts.URL},
					"scopes_supported":      []string{"mcp:tools"},
				})
			})
			mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"issuer":                           ts.URL,
					"authorization_endpoint":           ts.URL + "/authorize",
					"token_endpoint":                   ts.URL + "/token",
					"jwks_uri":                         ts.URL + "/jwks.json",
					"registration_endpoint":            ts.URL + "/register",
					"response_types_supported":         []string{"code"},
					"code_challenge_methods_supported": []string{"S256"},
					"authorization_response_iss_parameter_supported": true,
				})
			})
			mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"client_id":     clientID,
					"redirect_uris": []string{redirectURI},
				})
			})
			mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
				if err := r.ParseForm(); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if r.Form.Get("grant_type") != "authorization_code" ||
					r.Form.Get("code") != authCode ||
					r.Form.Get("redirect_uri") != redirectURI ||
					r.Form.Get("client_id") != clientID ||
					r.Form.Get("resource") != ts.URL+"/mcp" {
					http.Error(w, "invalid token request parameters", http.StatusBadRequest)
					return
				}

				verifier := r.Form.Get("code_verifier")
				sum := sha256.Sum256([]byte(verifier))
				gotChallenge := base64.RawURLEncoding.EncodeToString(sum[:])

				mu.Lock()
				wantChallenge := expectedChallenge
				tokenExchangeHits++
				mu.Unlock()
				if gotChallenge != wantChallenge {
					http.Error(w, "pkce verifier mismatch", http.StatusBadRequest)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"access_token":  tc.accessToken,
					"token_type":    "Bearer",
					"refresh_token": "refresh-tok-1",
					"expires_in":    3600,
					"scope":         "mcp:tools",
				})
			})
			mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+tc.accessToken {
					w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+ts.URL+`/.well-known/oauth-protected-resource/mcp", scope="mcp:tools"`)
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				mcpHandler.ServeHTTP(w, r)
			})

			ts = httptest.NewServer(mux)
			defer ts.Close()

			sec := secrets.NewMemoryStore()
			blobs := newMemoryBlobStore()
			mgr := NewManager(ManagerOptions{
				Secrets:        sec,
				Blobs:          blobs,
				HTTPClient:     ts.Client(),
				InitialBackoff: 5 * time.Millisecond,
				MaxBackoff:     20 * time.Millisecond,
				WaitBackoff: func(ctx context.Context, _ time.Duration) error {
					return ctx.Err()
				},
			})

			statusCh := make(chan ServerStatus, 32)
			mgr.OnStatusChange(func(st ServerStatus) {
				if st.ServerID == serverID {
					statusCh <- st
				}
			})

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			err := mgr.Start(ctx, []domain.MCPServer{
				{
					ID:      serverID,
					Name:    "OAuth Demo",
					Enabled: true,
					Transport: &domain.HTTPTransport{
						URL:  ts.URL + "/mcp",
						Auth: domain.HTTPAuth{Kind: domain.HTTPAuthOAuth},
					},
				},
			})
			if err != nil {
				t.Fatalf("Start failed: %v", err)
			}
			defer func() {
				stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer stopCancel()
				_ = mgr.Stop(stopCtx)
			}()

			waitForState(t, ctx, statusCh, StateNeedsAuth)

			authURLStr, err := mgr.StartOAuth(ctx, serverID, redirectURI)
			if err != nil {
				t.Fatalf("StartOAuth failed: %v", err)
			}
			authURL, err := url.Parse(authURLStr)
			if err != nil {
				t.Fatalf("parse auth url: %v", err)
			}
			q := authURL.Query()
			if q.Get("response_type") != "code" ||
				q.Get("code_challenge_method") != "S256" ||
				q.Get("client_id") != clientID ||
				q.Get("redirect_uri") != redirectURI ||
				q.Get("resource") != ts.URL+"/mcp" ||
				q.Get("scope") != "mcp:tools" ||
				q.Get("code_challenge") == "" ||
				q.Get("state") == "" {
				t.Fatalf("unexpected auth url query: %v", q)
			}

			mu.Lock()
			expectedChallenge = q.Get("code_challenge")
			mu.Unlock()

			cbURL := redirectURI + "?code=" + authCode + "&state=" + url.QueryEscape(q.Get("state")) + "&iss=" + url.QueryEscape(ts.URL)
			gotServerID, err := mgr.HandleOAuthCallback(ctx, cbURL)
			if err != nil {
				t.Fatalf("HandleOAuthCallback failed: %v", err)
			}
			if gotServerID != serverID {
				t.Fatalf("callback returned server %q, want %q", gotServerID, serverID)
			}

			if _, err := mgr.HandleOAuthCallback(ctx, cbURL); !errors.Is(err, ErrInvalidOAuthCallback) {
				t.Fatalf("expected ErrInvalidOAuthCallback on replayed state, got %v", err)
			}

			waitForState(t, ctx, statusCh, StateReady)

			secretKey := secrets.MCPOAuthKey(serverID)
			_, blobErr := blobs.GetBlob(secretKey)
			if tc.expectBlob && blobErr != nil {
				t.Fatalf("expected encrypted blob for >2560 byte token, got err=%v", blobErr)
			}
			if !tc.expectBlob && !errors.Is(blobErr, ErrBlobNotFound) {
				t.Fatalf("expected small token directly in secret store without blob, got blobErr=%v", blobErr)
			}

			mu.Lock()
			hits := tokenExchangeHits
			mu.Unlock()
			if hits != 1 {
				t.Fatalf("expected 1 token exchange call, got %d", hits)
			}

			out, err := mgr.CallQualifiedTool(ctx, "mcp__oauth-demo__whoami", json.RawMessage(`{}`))
			if err != nil {
				t.Fatalf("CallQualifiedTool after OAuth failed: %v", err)
			}
			if !strings.Contains(string(out), "authenticated-ok") {
				t.Fatalf("unexpected tool output: %s", string(out))
			}
		})
	}
}
