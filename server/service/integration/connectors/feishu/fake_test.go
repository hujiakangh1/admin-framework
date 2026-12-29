package feishu

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/assert"
)

type recorded struct {
	method, auth string
	query        url.Values
	body         map[string]any
}

// fakeFeishu serves the token endpoint and routes business endpoints, named
// "GET approval/v4/..." and still escaped, to handlers. A reply of
// "HTTP 403 text" is sent as that status with the text as its body.
type fakeFeishu struct {
	server     *httptest.Server
	tokenReply string
	handlers   map[string]func(recorded) string

	mu         sync.Mutex
	tokenCalls []map[string]any
	calls      []recorded
}

func newFake(t *testing.T) *fakeFeishu {
	f := &fakeFeishu{handlers: map[string]func(recorded) string{}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := recorded{method: r.Method, auth: r.Header.Get("Authorization"), query: r.URL.Query()}
		if r.Method == http.MethodPost {
			assert.Equal(t, "application/json; charset=utf-8", r.Header.Get("Content-Type"))
			assert.NoError(t, json.Unmarshal(raw, &call.body))
		} else {
			assert.Empty(t, raw)
		}
		reply := ""
		if endpoint := strings.TrimPrefix(r.URL.EscapedPath(), "/open-apis/"); endpoint == "auth/v3/tenant_access_token/internal" {
			assert.Equal(t, http.MethodPost, r.Method)
			f.mu.Lock()
			f.tokenCalls = append(f.tokenCalls, call.body)
			reply = f.tokenReply
			if reply == "" {
				reply = fmt.Sprintf(`{"code":0,"msg":"ok","tenant_access_token":"private-token-%d","expire":7200}`, len(f.tokenCalls))
			}
			f.mu.Unlock()
		} else {
			handler, ok := f.handlers[r.Method+" "+endpoint]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.mu.Lock()
			f.calls = append(f.calls, call)
			f.mu.Unlock()
			reply = handler(call)
		}
		if rest, ok := strings.CutPrefix(reply, "HTTP "); ok {
			code, text, _ := strings.Cut(rest, " ")
			status, err := strconv.Atoi(code)
			assert.NoError(t, err)
			w.WriteHeader(status)
			fmt.Fprint(w, text)
			return
		}
		fmt.Fprint(w, reply)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeFeishu) client() *HTTPClient {
	return NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: f.server.URL + "/", AppKey: "cli_test_app"}, f.server.Client(), transport.Credentials{AppSecret: "private-secret"})
}

// reply answers every call of an endpoint with the replies in turn, repeating
// the last one.
func (f *fakeFeishu) reply(endpoint string, replies ...string) {
	n := 0
	f.handlers[endpoint] = func(recorded) string {
		f.mu.Lock()
		defer f.mu.Unlock()
		reply := replies[min(n, len(replies)-1)]
		n++
		return reply
	}
}

func (f *fakeFeishu) auth() []string {
	var auth []string
	for _, call := range f.calls {
		auth = append(auth, call.auth)
	}
	return auth
}
