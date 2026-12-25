package beisen

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/assert"
)

// fakeBeisen serves the token endpoint and routes business endpoints to
// handlers that get the decoded JSON body. A reply of "HTTP 401" is sent as
// that status.
type fakeBeisen struct {
	server     *httptest.Server
	tokenReply string
	handlers   map[string]func(body map[string]any) string

	mu         sync.Mutex
	tokenCalls []map[string]any
	auth       []string
	bodies     map[string][]map[string]any
}

func newFake(t *testing.T) *fakeBeisen {
	f := &fakeBeisen{handlers: map[string]func(map[string]any) string{}, bodies: map[string][]map[string]any{}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Empty(t, r.URL.RawQuery)
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		assert.NoError(t, json.Unmarshal(raw, &body))
		reply := ""
		if r.URL.Path == "/token" {
			f.mu.Lock()
			f.tokenCalls = append(f.tokenCalls, body)
			reply = f.tokenReply
			if reply == "" {
				reply = fmt.Sprintf(`{"access_token":"private-token-%d","token_type":"bearer","expires_in":7200}`, len(f.tokenCalls))
			}
			f.mu.Unlock()
		} else {
			endpoint := strings.TrimPrefix(r.URL.Path, "/TenantBaseExternal/api/v5/")
			handler, ok := f.handlers[endpoint]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.mu.Lock()
			f.auth = append(f.auth, r.Header.Get("Authorization"))
			f.bodies[endpoint] = append(f.bodies[endpoint], body)
			f.mu.Unlock()
			reply = handler(body)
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

func (f *fakeBeisen) client() *HTTPClient {
	return NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: f.server.URL + "/", AppKey: "app-1", ExtraConfigJSON: `{"rootOrgId":900100000}`}, f.server.Client(), transport.Credentials{AppSecret: "private-secret"})
}

// reply answers every call of an endpoint with the replies in turn, repeating
// the last one.
func (f *fakeBeisen) reply(endpoint string, replies ...string) {
	n := 0
	f.handlers[endpoint] = func(map[string]any) string {
		f.mu.Lock()
		defer f.mu.Unlock()
		reply := replies[min(n, len(replies)-1)]
		n++
		return reply
	}
}
