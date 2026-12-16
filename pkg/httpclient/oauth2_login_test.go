package httpclient_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grafana/grafana-infinity-datasource/pkg/httpclient"
	"github.com/grafana/grafana-infinity-datasource/pkg/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend/proxy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLoginServer mimics an API like Xray Cloud: a login endpoint that answers with a
// bare JSON string and an API endpoint that only accepts the most recently issued token.
type fakeLoginServer struct {
	*httptest.Server
	mu      sync.Mutex
	logins  int
	current string
	body    map[string]string
	ctype   string
}

func newFakeLoginServer(t *testing.T, loginReply func(token string) string, loginStatus int) *fakeLoginServer {
	t.Helper()
	f := &fakeLoginServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		f.ctype = r.Header.Get("Content-Type")
		f.body = map[string]string{}
		if strings.HasPrefix(f.ctype, "application/json") {
			_ = json.Unmarshal(raw, &f.body)
		} else {
			values, _ := url.ParseQuery(string(raw))
			for k := range values {
				f.body[k] = values.Get(k)
			}
		}
		f.logins++
		f.current = fmt.Sprintf("tok-%d", f.logins)
		if loginStatus != 0 {
			w.WriteHeader(loginStatus)
			_, _ = w.Write([]byte(string(raw))) // echoes the credentials back
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(loginReply(f.current)))
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+f.current {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeLoginServer) loginCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.logins
}

func loginSettings(baseURL string, mutate func(*models.OAuth2Settings)) models.InfinitySettings {
	o := models.OAuth2Settings{
		OAuth2Type:   models.AuthOAuthLoginToken,
		ClientID:     "my-id",
		ClientSecret: "my-secret",
		TokenURL:     baseURL + "/login",
	}
	if mutate != nil {
		mutate(&o)
	}
	return models.InfinitySettings{
		AuthenticationMethod: models.AuthenticationMethodOAuth,
		OAuth2Settings:       o,
		TimeoutInSeconds:     10,
	}
}

func get(t *testing.T, client *http.Client, target string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func TestOAuth2LoginToken_BareStringTokenIsUsedAndCached(t *testing.T) {
	srv := newFakeLoginServer(t, func(token string) string { return `"` + token + `"` }, 0)
	client, err := httpclient.GetHTTPClient(context.Background(), loginSettings(srv.URL, nil))
	require.NoError(t, err)

	for i := 0; i < 3; i++ {
		status, err := get(t, client, srv.URL+"/api")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, status)
	}
	assert.Equal(t, 1, srv.loginCount(), "the token should be reused until it expires")
	assert.Equal(t, "application/json", srv.ctype)
	assert.Equal(t, map[string]string{"client_id": "my-id", "client_secret": "my-secret"}, srv.body)
}

func TestOAuth2LoginToken_LogsInAgainWhenServerReturns401(t *testing.T) {
	srv := newFakeLoginServer(t, func(token string) string { return `"` + token + `"` }, 0)
	client, err := httpclient.GetHTTPClient(context.Background(), loginSettings(srv.URL, nil))
	require.NoError(t, err)

	status, err := get(t, client, srv.URL+"/api")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	// the server stops accepting the cached token (revoked or expired early)
	srv.mu.Lock()
	srv.current = "revoked"
	srv.mu.Unlock()

	status, err = get(t, client, srv.URL+"/api")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status, "the request should be retried once with a new token")
	assert.Equal(t, 2, srv.loginCount())
}

func TestOAuth2LoginToken_FormBodyCustomFieldsAndTokenPath(t *testing.T) {
	srv := newFakeLoginServer(t, func(token string) string {
		return `{"data":{"items":[{"token":"` + token + `"}]},"expires_in":120}`
	}, 0)
	client, err := httpclient.GetHTTPClient(context.Background(), loginSettings(srv.URL, func(o *models.OAuth2Settings) {
		o.LoginBodyFormat = models.LoginBodyFormatForm
		o.LoginClientIDField = "user"
		o.LoginClientSecretField = "pass"
		o.LoginTokenPath = "data.items.0.token"
		o.EndpointParams = map[string]string{"grant": "api"}
	}))
	require.NoError(t, err)

	status, err := get(t, client, srv.URL+"/api")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "application/x-www-form-urlencoded", srv.ctype)
	assert.Equal(t, map[string]string{"user": "my-id", "pass": "my-secret", "grant": "api"}, srv.body)
}

func TestOAuth2LoginToken_FailedLoginDoesNotLeakCredentials(t *testing.T) {
	srv := newFakeLoginServer(t, nil, http.StatusBadRequest)
	client, err := httpclient.GetHTTPClient(context.Background(), loginSettings(srv.URL, nil))
	require.NoError(t, err)

	_, err = get(t, client, srv.URL+"/api")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 400")
	assert.NotContains(t, err.Error(), "my-secret")
}

func TestOAuth2LoginToken_MissingLoginURLIsAnError(t *testing.T) {
	_, err := httpclient.GetHTTPClient(context.Background(), loginSettings("", func(o *models.OAuth2Settings) { o.TokenURL = "" }))
	require.Error(t, err)
}

func TestOAuth2LoginToken_UsesSecureSocksProxy(t *testing.T) {
	tests := map[string]func(*models.OAuth2Settings){
		"default token header": nil,
		"custom token header":  func(o *models.OAuth2Settings) { o.AuthHeader = "X-Token" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			srv := newFakeLoginServer(t, func(token string) string { return `"` + token + `"` }, 0)

			// a proxy that records the connection and hangs up
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			t.Cleanup(func() { _ = listener.Close() })
			connected := make(chan struct{}, 1)
			go func() {
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					_ = conn.Close()
					select {
					case connected <- struct{}{}:
					default:
					}
				}
			}()

			settings := loginSettings(srv.URL, mutate)
			settings.ProxyOpts.ProxyOptions = &proxy.Options{
				Enabled:   true,
				ClientCfg: &proxy.ClientCfg{ProxyAddress: listener.Addr().String(), AllowInsecure: true},
			}
			client, err := httpclient.GetHTTPClient(context.Background(), settings)
			require.NoError(t, err)

			_, err = get(t, client, srv.URL+"/api")
			require.Error(t, err)
			select {
			case <-connected:
			case <-time.After(5 * time.Second):
				t.Fatal("the login request did not go through the proxy")
			}
			assert.Equal(t, 0, srv.loginCount(), "the login request must not bypass the proxy")
		})
	}
}
