package connectors_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKingdeeAuthenticationPostsSelectedCredentials(t *testing.T) {
	for _, mode := range []string{"app", "password"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, http.MethodPost, r.Method)
				endpoint := "LoginByAppSecret"
				if mode == "password" {
					endpoint = "ValidateUser"
				}
				assert.Equal(t, "/K3Cloud/Kingdee.BOS.WebApi.ServicesStub.AuthService."+endpoint+".common.kdsvc", r.URL.Path)
				assert.Empty(t, r.URL.RawQuery)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				var body map[string]any
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					return
				}
				assert.Equal(t, "test-account", body["acctID"])
				assert.Equal(t, "test-user", body["username"])
				assert.Equal(t, float64(1033), body["lcid"])
				if mode == "app" {
					assert.Equal(t, "test-app-id", body["appid"])
					assert.Equal(t, "test-app-secret", body["appsecret"])
					assert.NotContains(t, body, "password")
				} else {
					assert.Equal(t, "test-password", body["password"])
					assert.NotContains(t, body, "appsecret")
				}
				fmt.Fprint(w, `{"LoginResultType":1}`)
			}))
			defer server.Close()
			client := kingdee.NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: server.URL + "/K3Cloud/", AccountID: "test-account", AppKey: "test-app-id", ExtraConfigJSON: fmt.Sprintf(`{"authMode":%q,"lcid":1033}`, mode)}, server.Client(), transport.Credentials{Username: "test-user", Password: "test-password", AppSecret: "test-app-secret"})
			require.NoError(t, client.TestConnection(context.Background()))
			require.Equal(t, int32(1), calls.Load())
		})
	}
}

func TestLingxingAuthenticationUsesMultipartAndAcceptsNumericOrStringCode(t *testing.T) {
	for _, code := range []string{`200`, `"200"`} {
		t.Run(code, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, "/api/auth-server/oauth/access-token", r.URL.Path)
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Empty(t, r.URL.RawQuery)
				if !assert.NoError(t, r.ParseMultipartForm(4096)) {
					return
				}
				defer r.MultipartForm.RemoveAll()
				assert.Equal(t, "test-app-id", r.FormValue("appId"))
				assert.Equal(t, "test-app-secret", r.FormValue("appSecret"))
				fmt.Fprintf(w, `{"code":%s,"data":{"access_token":"private-token","expires_in":7199}}`, code)
			}))
			defer server.Close()
			client := lingxing.NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: server.URL, AppKey: "test-app-id"}, server.Client(), transport.Credentials{AppSecret: "test-app-secret"})
			require.NoError(t, client.TestConnection(context.Background()))
			require.Equal(t, int32(1), calls.Load())
		})
	}
}

type authClient interface{ TestConnection(context.Context) error }

func newTestClient(provider, baseURL string, client *http.Client) authClient {
	config := integrationModel.KingdeeLingxingConfig{BaseURL: baseURL, AccountID: "test-account", AppKey: "test-app-id"}
	credentials := transport.Credentials{Username: "test-user", AppSecret: "test-app-secret"}
	if provider == "kingdee" {
		return kingdee.NewHTTPClient(config, client, credentials)
	}
	return lingxing.NewHTTPClient(config, client, credentials)
}

func TestAuthenticationRejectsFailuresWithoutLeakingResponse(t *testing.T) {
	for _, provider := range []string{"kingdee", "lingxing"} {
		for _, tc := range []struct {
			name   string
			status int
			body   string
		}{
			{"rejected", 200, `{"LoginResultType":0,"code":"2001001","Message":"private-secret","msg":"private-secret"}`},
			{"missing success", 200, `{}`},
			{"missing token", 200, `{"code":200,"data":{}}`},
			{"malformed", 200, `<html>private-secret</html>`},
			{"HTTP error", 401, `private-secret`},
			{"too large", 200, strings.Repeat("x", 1024*1024+1)},
		} {
			t.Run(provider+"/"+tc.name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
				defer server.Close()
				err := newTestClient(provider, server.URL, server.Client()).TestConnection(context.Background())
				require.Error(t, err)
				require.NotContains(t, err.Error(), "private-secret")
				require.NotContains(t, err.Error(), server.URL)
			})
		}
	}
}

func TestAuthenticationDoesNotFollowRedirects(t *testing.T) {
	for _, provider := range []string{"kingdee", "lingxing"} {
		t.Run(provider, func(t *testing.T) {
			var leaked atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1) }))
			defer target.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
			}))
			defer server.Close()
			require.Error(t, newTestClient(provider, server.URL, server.Client()).TestConnection(context.Background()))
			require.Zero(t, leaked.Load())
		})
	}
}

func TestAuthenticationHonorsCancellationAndTimeout(t *testing.T) {
	for _, provider := range []string{"kingdee", "lingxing"} {
		t.Run(provider, func(t *testing.T) {
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				select {
				case <-r.Context().Done():
				case <-release:
				}
			}))
			defer server.Close()
			defer close(release)
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
			defer cancel()
			start := time.Now()
			require.Error(t, newTestClient(provider, server.URL, server.Client()).TestConnection(ctx))
			require.Less(t, time.Since(start), time.Second)
		})
	}
}
