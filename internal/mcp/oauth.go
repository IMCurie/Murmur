package mcp

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"github.com/IMCurie/ai-chatbot/internal/domain"
	"github.com/IMCurie/ai-chatbot/internal/secrets"
)

const (
	masterKeyBytes     = 32
	oauthStateTTL      = 10 * time.Minute
	maxTokenRespBytes  = 1 << 20
	blobPointerStorage = "blob"
	blobPointerVersion = 1
	defaultOAuthClient = "ai-chatbot"
	tokenRefreshLeeway = 30 * time.Second
)

type BlobStore interface {
	GetBlob(key string) ([]byte, error)
	SetBlob(key string, value []byte) error
	DeleteBlob(key string) error
}

type OAuthToken struct {
	AccessToken   string    `json:"accessToken"`
	TokenType     string    `json:"tokenType,omitempty"`
	RefreshToken  string    `json:"refreshToken,omitempty"`
	Expiry        time.Time `json:"expiry,omitempty"`
	Scope         string    `json:"scope,omitempty"`
	TokenEndpoint string    `json:"tokenEndpoint,omitempty"`
	ClientID      string    `json:"clientId,omitempty"`
	ClientSecret  string    `json:"clientSecret,omitempty"`
	Resource      string    `json:"resource,omitempty"`
}

func (t OAuthToken) expired(now time.Time) bool {
	if t.Expiry.IsZero() {
		return false
	}
	return !now.Add(tokenRefreshLeeway).Before(t.Expiry)
}

type blobPointer struct {
	Storage string `json:"storage"`
	Version int    `json:"v"`
}

type TokenStore struct {
	secrets secrets.Store
	blobs   BlobStore
	keyMu   sync.Mutex
}

func NewTokenStore(store secrets.Store, blobs BlobStore) *TokenStore {
	return &TokenStore{
		secrets: store,
		blobs:   blobs,
	}
}

func (s *TokenStore) Save(serverID domain.ServerID, token OAuthToken) error {
	if s == nil || s.secrets == nil {
		return ErrOAuthNotConfigured
	}
	if token.AccessToken == "" {
		return errors.New("mcp: oauth token missing access token")
	}

	raw, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("mcp: marshal oauth token: %w", err)
	}
	key := secrets.MCPOAuthKey(serverID)

	if len(raw) <= secrets.MaxSecretSize {
		if err := s.secrets.Set(key, raw); err != nil {
			return fmt.Errorf("mcp: store oauth token: %w", err)
		}
		if s.blobs != nil {
			_ = s.blobs.DeleteBlob(key)
		}
		return nil
	}

	if s.blobs == nil {
		return fmt.Errorf("mcp: oauth token (%d bytes) exceeds keychain limit (%d) and no blob store is configured", len(raw), secrets.MaxSecretSize)
	}

	masterKey, err := s.ensureMasterKey()
	if err != nil {
		return err
	}
	ciphertext, err := encryptAESGCM(masterKey, raw, []byte(key))
	if err != nil {
		return fmt.Errorf("mcp: encrypt oauth token: %w", err)
	}
	if err := s.blobs.SetBlob(key, ciphertext); err != nil {
		return fmt.Errorf("mcp: persist encrypted oauth token: %w", err)
	}

	ptr, err := json.Marshal(blobPointer{Storage: blobPointerStorage, Version: blobPointerVersion})
	if err != nil {
		return err
	}
	if err := s.secrets.Set(key, ptr); err != nil {
		_ = s.blobs.DeleteBlob(key)
		return fmt.Errorf("mcp: store oauth blob pointer: %w", err)
	}
	return nil
}

func (s *TokenStore) Load(serverID domain.ServerID) (*OAuthToken, error) {
	if s == nil || s.secrets == nil {
		return nil, secrets.ErrNotFound
	}
	key := secrets.MCPOAuthKey(serverID)
	raw, err := s.secrets.Get(key)
	if err != nil {
		return nil, err
	}

	var ptr blobPointer
	if json.Unmarshal(raw, &ptr) == nil && ptr.Storage == blobPointerStorage && ptr.Version == blobPointerVersion {
		if s.blobs == nil {
			return nil, errors.New("mcp: oauth token is stored in encrypted blob but no blob store is configured")
		}
		ciphertext, err := s.blobs.GetBlob(key)
		if err != nil {
			return nil, fmt.Errorf("mcp: load encrypted oauth token: %w", err)
		}
		masterKey, err := s.secrets.Get(secrets.MasterEncryptionKey())
		if err != nil {
			return nil, fmt.Errorf("mcp: load master encryption key: %w", err)
		}
		raw, err = decryptAESGCM(masterKey, ciphertext, []byte(key))
		if err != nil {
			return nil, fmt.Errorf("mcp: decrypt oauth token: %w", err)
		}
	}

	var tok OAuthToken
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, fmt.Errorf("mcp: decode oauth token: %w", err)
	}
	return &tok, nil
}

func (s *TokenStore) Delete(serverID domain.ServerID) error {
	if s == nil || s.secrets == nil {
		return nil
	}
	key := secrets.MCPOAuthKey(serverID)
	err := s.secrets.Delete(key)
	if s.blobs != nil {
		blobErr := s.blobs.DeleteBlob(key)
		if err == nil && blobErr != nil && !errors.Is(blobErr, ErrBlobNotFound) && !errors.Is(blobErr, secrets.ErrNotFound) {
			err = blobErr
		}
	}
	return err
}

func (s *TokenStore) ensureMasterKey() ([]byte, error) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()

	keyName := secrets.MasterEncryptionKey()
	existing, err := s.secrets.Get(keyName)
	if err == nil {
		if len(existing) != masterKeyBytes {
			return nil, fmt.Errorf("mcp: invalid master encryption key length %d", len(existing))
		}
		return existing, nil
	}
	if !errors.Is(err, secrets.ErrNotFound) {
		return nil, fmt.Errorf("mcp: read master encryption key: %w", err)
	}

	key := make([]byte, masterKeyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("mcp: generate master encryption key: %w", err)
	}
	if err := s.secrets.Set(keyName, key); err != nil {
		return nil, fmt.Errorf("mcp: store master encryption key: %w", err)
	}
	return key, nil
}

func encryptAESGCM(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

func decryptAESGCM(key, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("ciphertext shorter than nonce")
	}
	nonce, body := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, body, aad)
}

type oauthChallenge struct {
	resourceMetadataURL string
	scope               string
}

type pendingOAuthFlow struct {
	serverID        domain.ServerID
	redirectURI     string
	codeVerifier    string
	tokenEndpoint   string
	clientID        string
	clientSecret    string
	resource        string
	scope           string
	issuer          string
	requireIssCheck bool
	createdAt       time.Time
}

func generatePKCE() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func generateOAuthState() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func parseAuthChallenge(headers []string) oauthChallenge {
	challenges, err := oauthex.ParseWWWAuthenticate(headers)
	if err != nil {
		return oauthChallenge{}
	}
	for _, ch := range challenges {
		if ch.Scheme != "bearer" {
			continue
		}
		return oauthChallenge{
			resourceMetadataURL: ch.Params["resource_metadata"],
			scope:               ch.Params["scope"],
		}
	}
	return oauthChallenge{}
}

func (m *Manager) StartOAuth(ctx context.Context, serverID domain.ServerID, redirectURI string) (string, error) {
	if strings.TrimSpace(redirectURI) == "" {
		return "", fmt.Errorf("%w: redirect URI is required", ErrOAuthNotConfigured)
	}
	if m.tokens == nil || m.tokens.secrets == nil {
		return "", ErrOAuthNotConfigured
	}

	m.mu.RLock()
	entry, ok := m.servers[serverID]
	if !ok {
		m.mu.RUnlock()
		return "", fmt.Errorf("%w: %s", ErrServerNotFound, serverID)
	}
	cfg := entry.config
	challenge := entry.getAuthChallenge()
	m.mu.RUnlock()

	httpTransport, ok := cfg.Transport.(*domain.HTTPTransport)
	if !ok {
		return "", fmt.Errorf("%w: server %s does not use http transport", ErrOAuthNotConfigured, serverID)
	}

	client := m.httpClient()
	resourceURL := httpTransport.URL

	if challenge.resourceMetadataURL == "" {
		if probed := probeAuthChallenge(ctx, client, resourceURL); probed.resourceMetadataURL != "" || probed.scope != "" {
			challenge = probed
			entry.setAuthChallenge(probed)
		}
	}

	prm, err := discoverProtectedResource(ctx, client, resourceURL, challenge.resourceMetadataURL)
	if err != nil {
		return "", fmt.Errorf("mcp oauth: discover protected resource: %w", err)
	}

	issuer := ""
	scope := challenge.scope
	if prm != nil {
		if len(prm.AuthorizationServers) > 0 {
			issuer = prm.AuthorizationServers[0]
		}
		if scope == "" && len(prm.ScopesSupported) > 0 {
			scope = strings.Join(prm.ScopesSupported, " ")
		}
	}
	if issuer == "" {
		u, err := url.Parse(resourceURL)
		if err != nil {
			return "", fmt.Errorf("mcp oauth: parse server url: %w", err)
		}
		issuer = u.Scheme + "://" + u.Host
	}

	asm, err := discoverAuthServer(ctx, client, issuer)
	if err != nil {
		return "", fmt.Errorf("mcp oauth: discover authorization server: %w", err)
	}
	if asm.AuthorizationEndpoint == "" || asm.TokenEndpoint == "" {
		return "", errors.New("mcp oauth: authorization server metadata missing endpoints")
	}
	if len(asm.CodeChallengeMethodsSupported) > 0 && !slices.Contains(asm.CodeChallengeMethodsSupported, "S256") {
		return "", errors.New("mcp oauth: authorization server does not support PKCE S256")
	}

	clientID := m.opts.OAuthClientID
	clientSecret := ""
	if asm.RegistrationEndpoint != "" {
		reg, err := oauthex.RegisterClient(ctx, asm.RegistrationEndpoint, &oauthex.ClientRegistrationMetadata{
			RedirectURIs:            []string{redirectURI},
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"authorization_code", "refresh_token"},
			ResponseTypes:           []string{"code"},
			ClientName:              m.opts.ClientName,
			ApplicationType:         "native",
		}, client)
		if err != nil {
			return "", fmt.Errorf("mcp oauth: dynamic client registration: %w", err)
		}
		clientID = reg.ClientID
		clientSecret = reg.ClientSecret
	}
	if clientID == "" {
		clientID = defaultOAuthClient
	}

	verifier, codeChallenge, err := generatePKCE()
	if err != nil {
		return "", fmt.Errorf("mcp oauth: generate pkce: %w", err)
	}
	state, err := generateOAuthState()
	if err != nil {
		return "", fmt.Errorf("mcp oauth: generate state: %w", err)
	}

	authURL, err := url.Parse(asm.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("mcp oauth: parse authorization endpoint: %w", err)
	}
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("resource", resourceURL)
	if scope != "" {
		q.Set("scope", scope)
	}
	authURL.RawQuery = q.Encode()

	now := m.opts.Now()
	m.oauthMu.Lock()
	for k, p := range m.pendingOAuth {
		if now.Sub(p.createdAt) > oauthStateTTL {
			delete(m.pendingOAuth, k)
		}
	}
	m.pendingOAuth[state] = pendingOAuthFlow{
		serverID:        serverID,
		redirectURI:     redirectURI,
		codeVerifier:    verifier,
		tokenEndpoint:   asm.TokenEndpoint,
		clientID:        clientID,
		clientSecret:    clientSecret,
		resource:        resourceURL,
		scope:           scope,
		issuer:          asm.Issuer,
		requireIssCheck: asm.AuthorizationResponseIssParameterSupported,
		createdAt:       now,
	}
	m.oauthMu.Unlock()

	return authURL.String(), nil
}

func (m *Manager) HandleOAuthCallback(ctx context.Context, rawCallbackURL string) (domain.ServerID, error) {
	if m.tokens == nil || m.tokens.secrets == nil {
		return "", ErrOAuthNotConfigured
	}
	parsed, err := url.Parse(rawCallbackURL)
	if err != nil {
		return "", fmt.Errorf("%w: parse callback url: %v", ErrInvalidOAuthCallback, err)
	}
	q := parsed.Query()
	state := q.Get("state")
	if state == "" {
		return "", fmt.Errorf("%w: missing state", ErrInvalidOAuthCallback)
	}

	m.oauthMu.Lock()
	pending, ok := m.pendingOAuth[state]
	delete(m.pendingOAuth, state)
	m.oauthMu.Unlock()

	if !ok || m.opts.Now().Sub(pending.createdAt) > oauthStateTTL {
		return "", fmt.Errorf("%w: unknown or expired state", ErrInvalidOAuthCallback)
	}

	if errCode := q.Get("error"); errCode != "" {
		desc := q.Get("error_description")
		if desc != "" {
			return pending.serverID, fmt.Errorf("mcp oauth: %s: %s", errCode, desc)
		}
		return pending.serverID, fmt.Errorf("mcp oauth: %s", errCode)
	}

	code := q.Get("code")
	if code == "" {
		return pending.serverID, fmt.Errorf("%w: missing authorization code", ErrInvalidOAuthCallback)
	}

	if pending.requireIssCheck {
		if iss := q.Get("iss"); iss != pending.issuer {
			return pending.serverID, fmt.Errorf("%w: issuer mismatch", ErrInvalidOAuthCallback)
		}
	}

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {pending.redirectURI},
		"client_id":     {pending.clientID},
		"code_verifier": {pending.codeVerifier},
		"resource":      {pending.resource},
	}
	if pending.clientSecret != "" {
		form.Set("client_secret", pending.clientSecret)
	}

	tok, err := exchangeTokenForm(ctx, m.httpClient(), pending.tokenEndpoint, form, m.opts.Now())
	if err != nil {
		return pending.serverID, fmt.Errorf("mcp oauth: exchange code: %w", err)
	}
	tok.TokenEndpoint = pending.tokenEndpoint
	tok.ClientID = pending.clientID
	tok.ClientSecret = pending.clientSecret
	tok.Resource = pending.resource
	if tok.Scope == "" {
		tok.Scope = pending.scope
	}

	if err := m.tokens.Save(pending.serverID, tok); err != nil {
		return pending.serverID, err
	}

	m.mu.RLock()
	entry, exists := m.servers[pending.serverID]
	m.mu.RUnlock()
	if exists && entry.config.Enabled {
		if entry.status().State == StateNeedsAuth {
			m.setStatus(entry, StateConnecting, "", 0)
		}
		entry.wake()
	}

	return pending.serverID, nil
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func exchangeTokenForm(ctx context.Context, client *http.Client, endpoint string, form url.Values, now time.Time) (OAuthToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return OAuthToken{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return OAuthToken{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenRespBytes))
	if err != nil {
		return OAuthToken{}, err
	}

	var parsed oauthTokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return OAuthToken{}, fmt.Errorf("token endpoint status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return OAuthToken{}, fmt.Errorf("decode token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || parsed.Error != "" {
		if parsed.Error != "" {
			if parsed.ErrorDesc != "" {
				return OAuthToken{}, fmt.Errorf("%s: %s", parsed.Error, parsed.ErrorDesc)
			}
			return OAuthToken{}, errors.New(parsed.Error)
		}
		return OAuthToken{}, fmt.Errorf("token endpoint status %d", resp.StatusCode)
	}
	if parsed.AccessToken == "" {
		return OAuthToken{}, errors.New("token response missing access_token")
	}

	tok := OAuthToken{
		AccessToken:  parsed.AccessToken,
		TokenType:    parsed.TokenType,
		RefreshToken: parsed.RefreshToken,
		Scope:        parsed.Scope,
	}
	if tok.TokenType == "" {
		tok.TokenType = "Bearer"
	}
	if parsed.ExpiresIn > 0 {
		tok.Expiry = now.Add(time.Duration(parsed.ExpiresIn) * time.Second)
	}
	return tok, nil
}

func probeAuthChallenge(ctx context.Context, client *http.Client, resourceURL string) oauthChallenge {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resourceURL, nil)
	if err != nil {
		return oauthChallenge{}
	}
	resp, err := client.Do(req)
	if err != nil {
		return oauthChallenge{}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
		return oauthChallenge{}
	}
	return parseAuthChallenge(resp.Header.Values("WWW-Authenticate"))
}

func discoverProtectedResource(ctx context.Context, client *http.Client, resourceURL, hintedMetadataURL string) (*oauthex.ProtectedResourceMetadata, error) {
	if hintedMetadataURL != "" {
		prm, err := oauthex.GetProtectedResourceMetadata(ctx, hintedMetadataURL, resourceURL, client)
		if err != nil {
			return nil, err
		}
		return prm, nil
	}

	u, err := url.Parse(resourceURL)
	if err != nil {
		return nil, err
	}
	origin := u.Scheme + "://" + u.Host
	var candidates []string
	cleanPath := strings.TrimSuffix(u.Path, "/")
	if cleanPath != "" && cleanPath != "/" {
		candidates = append(candidates, origin+"/.well-known/oauth-protected-resource"+cleanPath)
	}
	candidates = append(candidates, origin+"/.well-known/oauth-protected-resource")

	for _, metaURL := range candidates {
		prm, err := oauthex.GetProtectedResourceMetadata(ctx, metaURL, resourceURL, client)
		if err == nil && prm != nil {
			return prm, nil
		}
	}
	return nil, nil
}

func discoverAuthServer(ctx context.Context, client *http.Client, issuer string) (*oauthex.AuthServerMeta, error) {
	u, err := url.Parse(issuer)
	if err != nil {
		return nil, err
	}
	origin := u.Scheme + "://" + u.Host
	cleanPath := strings.TrimSuffix(u.Path, "/")

	var candidates []string
	if cleanPath != "" && cleanPath != "/" {
		candidates = append(candidates,
			origin+"/.well-known/oauth-authorization-server"+cleanPath,
			origin+"/.well-known/openid-configuration"+cleanPath,
			origin+cleanPath+"/.well-known/openid-configuration",
		)
	} else {
		candidates = append(candidates,
			origin+"/.well-known/oauth-authorization-server",
			origin+"/.well-known/openid-configuration",
		)
	}

	var lastErr error
	for _, metaURL := range candidates {
		asm, err := oauthex.GetAuthServerMeta(ctx, metaURL, issuer, client)
		if err != nil {
			lastErr = err
			continue
		}
		if asm != nil {
			return asm, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("no authorization server metadata found for issuer %q", issuer)
}

type attemptAuthTracker struct {
	unauthorized atomic.Bool
	mu           sync.Mutex
	challenge    oauthChallenge
}

func (t *attemptAuthTracker) recordUnauthorized(headers []string) {
	t.unauthorized.Store(true)
	ch := parseAuthChallenge(headers)
	if ch.resourceMetadataURL == "" && ch.scope == "" {
		return
	}
	t.mu.Lock()
	t.challenge = ch
	t.mu.Unlock()
}

func (t *attemptAuthTracker) sawUnauthorized() bool {
	return t.unauthorized.Load()
}

func (t *attemptAuthTracker) getChallenge() oauthChallenge {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.challenge
}

type httpAuthRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
	tracker *attemptAuthTracker
}

func (rt *httpAuthRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range rt.headers {
		clone.Header.Set(k, v)
	}
	resp, err := rt.base.RoundTrip(clone)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		rt.tracker.recordUnauthorized(resp.Header.Values("WWW-Authenticate"))
	}
	return resp, nil
}

type managerOAuthHandler struct {
	manager  *Manager
	entry    *serverEntry
	tracker  *attemptAuthTracker
	refreshM sync.Mutex
}

func (h *managerOAuthHandler) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	if h.manager.tokens == nil {
		return nil, nil
	}
	tok, err := h.manager.tokens.Load(h.entry.config.ID)
	if err != nil {
		if errors.Is(err, secrets.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}

	if tok.expired(h.manager.opts.Now()) && tok.RefreshToken != "" && tok.TokenEndpoint != "" {
		h.refreshM.Lock()
		refreshed, rerr := h.refreshLocked(ctx, *tok)
		h.refreshM.Unlock()
		if rerr == nil {
			tok = &refreshed
		}
	}

	return oauth2.StaticTokenSource(&oauth2.Token{
		AccessToken:  tok.AccessToken,
		TokenType:    tok.TokenType,
		RefreshToken: tok.RefreshToken,
		Expiry:       tok.Expiry,
	}), nil
}

func (h *managerOAuthHandler) refreshLocked(ctx context.Context, current OAuthToken) (OAuthToken, error) {
	latest, err := h.manager.tokens.Load(h.entry.config.ID)
	if err == nil && !latest.expired(h.manager.opts.Now()) {
		return *latest, nil
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {current.RefreshToken},
	}
	if current.ClientID != "" {
		form.Set("client_id", current.ClientID)
	}
	if current.ClientSecret != "" {
		form.Set("client_secret", current.ClientSecret)
	}
	if current.Resource != "" {
		form.Set("resource", current.Resource)
	}

	next, err := exchangeTokenForm(ctx, h.manager.httpClient(), current.TokenEndpoint, form, h.manager.opts.Now())
	if err != nil {
		return OAuthToken{}, err
	}
	if next.RefreshToken == "" {
		next.RefreshToken = current.RefreshToken
	}
	next.TokenEndpoint = current.TokenEndpoint
	next.ClientID = current.ClientID
	next.ClientSecret = current.ClientSecret
	next.Resource = current.Resource
	if next.Scope == "" {
		next.Scope = current.Scope
	}
	if err := h.manager.tokens.Save(h.entry.config.ID, next); err != nil {
		return OAuthToken{}, err
	}
	return next, nil
}

func (h *managerOAuthHandler) Authorize(_ context.Context, _ *http.Request, resp *http.Response) error {
	if resp != nil {
		h.tracker.recordUnauthorized(resp.Header.Values("WWW-Authenticate"))
		if ch := h.tracker.getChallenge(); ch.resourceMetadataURL != "" || ch.scope != "" {
			h.entry.setAuthChallenge(ch)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}
	return ErrAuthRequired
}
