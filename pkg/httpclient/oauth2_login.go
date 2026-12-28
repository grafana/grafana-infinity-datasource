package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend/tracing"
	"golang.org/x/oauth2"
)

const (
	defaultLoginTokenTTLSeconds = 3600
	defaultLoginClientIDField   = "client_id"
	defaultLoginSecretField     = "client_secret"
	maxLoginResponseBytes       = 1 << 20
)

// loginTokenSource gets a token by calling a login endpoint that does not follow the
// OAuth2 token response format (for example Xray Cloud, which answers with a bare JSON
// string). The token is cached until it expires and can be invalidated by the caller.
type loginTokenSource struct {
	client   *http.Client
	settings models.OAuth2Settings
	mu       sync.Mutex
	token    *oauth2.Token
}

// Token returns the cached token, or logs in again when there is none or it has expired.
func (s *loginTokenSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != nil && s.token.Valid() {
		return s.token, nil
	}
	token, err := s.login()
	if err != nil {
		return nil, err
	}
	s.token = token
	return token, nil
}

// Invalidate drops the cached token so the next call to Token logs in again.
func (s *loginTokenSource) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = nil
}

func (s *loginTokenSource) login() (*oauth2.Token, error) {
	timeout := 30 * time.Second
	if s.client != nil && s.client.Timeout > 0 {
		timeout = s.client.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	body, contentType, err := buildLoginBody(s.settings)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.settings.TokenURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("login token request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("login token request failed: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLoginResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("reading login token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		// the response body is not included on purpose: it may echo the credentials
		return nil, fmt.Errorf("login token request failed with status %d", resp.StatusCode)
	}
	accessToken, expiresIn, err := parseLoginResponse(data, s.settings.LoginTokenPath)
	if err != nil {
		return nil, err
	}
	ttl := s.settings.LoginTokenTTLSeconds
	if expiresIn > 0 {
		ttl = expiresIn
	}
	if ttl <= 0 {
		ttl = defaultLoginTokenTTLSeconds
	}
	return &oauth2.Token{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		Expiry:      time.Now().Add(time.Duration(ttl) * time.Second),
	}, nil
}

// buildLoginBody builds the login request body from the client id, client secret and
// any extra endpoint params. The body is JSON unless the login body format is "form".
func buildLoginBody(settings models.OAuth2Settings) ([]byte, string, error) {
	idField := strings.TrimSpace(settings.LoginClientIDField)
	if idField == "" {
		idField = defaultLoginClientIDField
	}
	secretField := strings.TrimSpace(settings.LoginClientSecretField)
	if secretField == "" {
		secretField = defaultLoginSecretField
	}
	fields := map[string]string{}
	for k, v := range settings.EndpointParams {
		if k != "" && v != "" {
			fields[k] = v
		}
	}
	fields[idField] = settings.ClientID
	fields[secretField] = settings.ClientSecret
	if settings.LoginBodyFormat == models.LoginBodyFormatForm {
		values := url.Values{}
		for k, v := range fields {
			values.Set(k, v)
		}
		return []byte(values.Encode()), "application/x-www-form-urlencoded", nil
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return nil, "", fmt.Errorf("building login request body: %w", err)
	}
	return body, "application/json", nil
}

// parseLoginResponse reads the token out of a login response. Without a token path it
// accepts a bare JSON string ("abc"), a JSON object with an access_token field, or a
// plain text body. With a token path (for example "data.token" or "items.0.token") the
// response must be JSON and the value at that path is used. The second return value is
// the lifetime in seconds from an expires_in field, or 0 when the response has none.
func parseLoginResponse(data []byte, tokenPath string) (string, int, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return "", 0, errors.New("login token response is empty")
	}
	var parsed any
	isJSON := json.Unmarshal(trimmed, &parsed) == nil
	token := ""
	expiresIn := 0
	switch {
	case strings.TrimSpace(tokenPath) != "":
		if !isJSON {
			return "", 0, errors.New("login token response is not JSON, so the token path cannot be used")
		}
		value, ok := lookupJSONPath(parsed, tokenPath)
		if !ok {
			return "", 0, fmt.Errorf("token path %q was not found in the login response", tokenPath)
		}
		text, ok := value.(string)
		if !ok {
			return "", 0, fmt.Errorf("value at token path %q is not a string", tokenPath)
		}
		token = text
		if obj, ok := parsed.(map[string]any); ok {
			expiresIn = readExpiresIn(obj)
		}
	case isJSON:
		switch v := parsed.(type) {
		case string:
			token = v
		case map[string]any:
			if text, ok := v["access_token"].(string); ok {
				token = text
			}
			expiresIn = readExpiresIn(v)
		}
	default:
		token = string(trimmed)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", 0, errors.New("could not find a token in the login response")
	}
	return token, expiresIn, nil
}

func readExpiresIn(obj map[string]any) int {
	switch v := obj["expires_in"].(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return 0
}

// lookupJSONPath follows a dot separated path through objects and arrays.
func lookupJSONPath(root any, path string) (any, bool) {
	current := root
	for _, part := range strings.Split(strings.TrimSpace(path), ".") {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			current = next
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			current = node[idx]
		default:
			return nil, false
		}
	}
	return current, true
}

// reloginTransport retries a request once with a fresh token when the server answers 401,
// for example because the token was revoked or expired earlier than expected.
type reloginTransport struct {
	base       http.RoundTripper
	invalidate func()
}

func (t *reloginTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	hasBody := req.Body != nil && req.Body != http.NoBody
	if hasBody && req.GetBody == nil {
		return resp, nil // the body cannot be replayed
	}
	retry := req.Clone(req.Context())
	if hasBody {
		body, bodyErr := req.GetBody()
		if bodyErr != nil {
			return resp, nil
		}
		retry.Body = body
	}
	t.invalidate()
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return t.base.RoundTrip(retry)
}

func isOAuthLoginTokenConfigured(settings models.InfinitySettings) bool {
	return settings.AuthenticationMethod == models.AuthenticationMethodOAuth && settings.OAuth2Settings.OAuth2Type == models.AuthOAuthLoginToken
}

func applyOAuthLoginToken(ctx context.Context, httpClient *http.Client, settings models.InfinitySettings) (*http.Client, error) {
	_, span := tracing.DefaultTracer().Start(ctx, "ApplyOAuthLoginToken")
	defer span.End()
	if !isOAuthLoginTokenConfigured(settings) {
		return httpClient, nil
	}
	if strings.TrimSpace(settings.OAuth2Settings.TokenURL) == "" {
		return httpClient, errors.New("login endpoint (token url) is not configured")
	}
	source := &loginTokenSource{
		client:   getOAuthTokenClient(httpClient, settings.OAuth2Settings.TokenHeaders),
		settings: settings.OAuth2Settings,
	}
	httpClient = &http.Client{
		Transport: &oauth2.Transport{Source: source, Base: httpClient.Transport},
		Timeout:   httpClient.Timeout,
	}
	httpClient.Transport = getCustomOAuth2Transport(settings, httpClient)
	httpClient.Transport = &reloginTransport{base: httpClient.Transport, invalidate: source.Invalidate}
	return httpClient, nil
}
