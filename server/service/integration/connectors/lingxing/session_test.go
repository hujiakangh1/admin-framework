package lingxing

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
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const testAppID = "ak_test12345678x"

// fakeLingxing serves the token endpoints and routes business calls to
// handlers by path. Each business handler gets the decoded JSON body.
type fakeLingxing struct {
	t        *testing.T
	server   *httptest.Server
	tokens   atomic.Int32
	refresh  atomic.Int32
	calls    map[string]*atomic.Int32
	handlers map[string]func(r *http.Request, body map[string]any) string
	nextTok  func(kind string) string
}

func newFakeLingxing(t *testing.T) *fakeLingxing {
	f := &fakeLingxing{t: t, calls: map[string]*atomic.Int32{}, handlers: map[string]func(*http.Request, map[string]any) string{}}
	f.nextTok = func(kind string) string { return "t1" }
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth-server/oauth/access-token":
			f.tokens.Add(1)
			fmt.Fprintf(w, `{"code":"200","msg":"OK","data":{"access_token":%q,"refresh_token":"r1","expires_in":7199}}`, f.nextTok("token"))
			return
		case "/api/auth-server/oauth/refresh":
			f.refresh.Add(1)
			require.NoError(t, r.ParseMultipartForm(1<<20))
			require.Equal(t, "r1", r.FormValue("refreshToken"))
			fmt.Fprintf(w, `{"code":"200","msg":"OK","data":{"access_token":%q,"refresh_token":"r2","expires_in":7199}}`, f.nextTok("refresh"))
			return
		}
		handler, ok := f.handlers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.count(r.URL.Path).Add(1)
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		if len(raw) > 0 {
			require.NoError(t, json.Unmarshal(raw, &body))
		}
		fmt.Fprint(w, handler(r, body))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeLingxing) count(path string) *atomic.Int32 {
	if f.calls[path] == nil {
		f.calls[path] = &atomic.Int32{}
	}
	return f.calls[path]
}

func (f *fakeLingxing) client(extra string) *HTTPClient {
	c := NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: f.server.URL, AppKey: testAppID, ExtraConfigJSON: extra}, f.server.Client(), transport.Credentials{AppSecret: "secret-value"})
	c.now = func() time.Time { return time.Date(2026, 12, 15, 4, 0, 0, 0, time.UTC) }
	return c
}

type envelope struct {
	Data json.RawMessage `json:"data"`
}

func TestCallSendsSignedQueryAndJSONBody(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		q := r.URL.Query()
		require.Equal(t, testAppID, q.Get("app_key"))
		require.Equal(t, "t1", q.Get("access_token"))
		require.Equal(t, "1797307200", q.Get("timestamp"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.Equal(t, float64(5), body["length"])
		expected, err := sign(map[string]any{"app_key": testAppID, "access_token": "t1", "timestamp": int64(1797307200), "length": 5, "name": "仓<A>"}, testAppID)
		require.NoError(t, err)
		require.Equal(t, expected, q.Get("sign"))
		return `{"code":0,"msg":"","data":[1,2]}`
	}
	var out envelope
	err := f.client("").call(context.Background(), "erp/test", "lingxing test", map[string]any{"length": 5, "name": "仓<A>"}, &out)
	require.NoError(t, err)
	require.JSONEq(t, `[1,2]`, string(out.Data))
}

func TestCallRefreshesTokenOnceOnExpiry(t *testing.T) {
	f := newFakeLingxing(t)
	f.nextTok = func(kind string) string {
		if kind == "refresh" {
			return "t2"
		}
		return "t1"
	}
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		if r.URL.Query().Get("access_token") == "t1" {
			return `{"code":2001003,"msg":"access token expired"}`
		}
		return `{"code":0,"data":[]}`
	}
	require.NoError(t, f.client("").call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{}))
	require.Equal(t, int32(1), f.tokens.Load())
	require.Equal(t, int32(1), f.refresh.Load())
	require.Equal(t, int32(2), f.count("/erp/test").Load())
}

func TestCallGivesUpAfterOneRefresh(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		return `{"code":"2001003","msg":"access token expired"}`
	}
	err := f.client("").call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{})
	require.Error(t, err)
	require.Equal(t, int32(2), f.count("/erp/test").Load())
	require.Equal(t, int32(1), f.refresh.Load())
}

func TestCallReportsRateLimit(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		return `{"code":3001008,"msg":"too many requests"}`
	}
	c := f.client("")
	c.sleep = func(context.Context, time.Duration) error { return nil }
	err := c.call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "rate_limited:"), err.Error())
	// One call plus three bounded retries.
	require.Equal(t, int32(4), f.count("/erp/test").Load())
}

func TestCallErrorTruncatesMsgAndHidesSecrets(t *testing.T) {
	f := newFakeLingxing(t)
	long := strings.Repeat("错", 300)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		return fmt.Sprintf(`{"code":500,"msg":%q}`, long)
	}
	err := f.client("").call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{})
	require.Error(t, err)
	msg := err.Error()
	require.Contains(t, msg, "code 500")
	require.Less(t, len([]rune(msg)), 300)
	require.NotContains(t, msg, "t1")
	require.NotContains(t, msg, "secret-value")
	require.NotContains(t, msg, f.server.URL)
}

func TestCallReusesTokenAcrossCalls(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string { return `{"code":0,"data":[]}` }
	c := f.client("")
	require.NoError(t, c.call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{}))
	require.NoError(t, c.call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{}))
	require.Equal(t, int32(1), f.tokens.Load())
}

func TestCallRetriesRateLimitWithBackoff(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers["/erp/test"] = func(r *http.Request, body map[string]any) string {
		if f.count("/erp/test").Load() < 3 {
			return `{"code":3001008,"msg":"too many requests"}`
		}
		return `{"code":0,"data":[]}`
	}
	c := f.client("")
	var waits []time.Duration
	c.sleep = func(ctx context.Context, d time.Duration) error {
		waits = append(waits, d)
		return nil
	}
	require.NoError(t, c.call(context.Background(), "erp/test", "lingxing test", map[string]any{}, &envelope{}))
	require.Equal(t, []time.Duration{time.Second, 2 * time.Second}, waits)
}
