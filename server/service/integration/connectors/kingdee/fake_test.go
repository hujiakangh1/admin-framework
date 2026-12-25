package kingdee

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const servicePrefix = "/Kingdee.BOS.WebApi.ServicesStub.DynamicFormService."

// fakeKingdee serves app-secret login and routes business services
// (ExecuteBillQuery, Save) to handlers that get the decoded JSON body. A
// handler reply of "HTTP 502" is sent as that status.
type fakeKingdee struct {
	t         *testing.T
	server    *httptest.Server
	logins    atomic.Int32
	loginBody string
	calls     map[string]*atomic.Int32
	handlers  map[string]func(r *http.Request, body map[string]any) string
}

func newFakeKingdee(t *testing.T) *fakeKingdee {
	f := &fakeKingdee{t: t, calls: map[string]*atomic.Int32{}, handlers: map[string]func(*http.Request, map[string]any) string{}}
	f.loginBody = `{"LoginResultType":1}`
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "AuthService.LoginByAppSecret") {
			n := f.logins.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: fmt.Sprintf("s%d", n)})
			fmt.Fprint(w, f.loginBody)
			return
		}
		service := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, servicePrefix), ".common.kdsvc")
		handler, ok := f.handlers[service]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.count(service).Add(1)
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		require.NoError(t, json.Unmarshal(raw, &body))
		reply := handler(r, body)
		if code, ok := strings.CutPrefix(reply, "HTTP "); ok {
			status, err := strconv.Atoi(code)
			require.NoError(t, err)
			w.WriteHeader(status)
			return
		}
		fmt.Fprint(w, reply)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeKingdee) count(service string) *atomic.Int32 {
	if f.calls[service] == nil {
		f.calls[service] = &atomic.Int32{}
	}
	return f.calls[service]
}

func (f *fakeKingdee) client(extra string) *HTTPClient {
	return NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: f.server.URL, AccountID: "acct", AppKey: "app-1", ExtraConfigJSON: extra}, f.server.Client(), transport.Credentials{Username: "user", AppSecret: "secret-value"})
}

func sessionCookie(r *http.Request) string {
	cookie, err := r.Cookie("kdservice-sessionid")
	if err != nil {
		return ""
	}
	return cookie.Value
}

// queryData returns the ExecuteBillQuery parameters of a request body.
func queryData(body map[string]any) map[string]any {
	return body["data"].(map[string]any)
}

// singlePage returns values for the first page and no rows after it.
func singlePage(body map[string]any, values ...[]any) string {
	if queryData(body)["StartRow"].(float64) > 0 {
		return `[]`
	}
	return rows(values...)
}

func rows(values ...[]any) string {
	encoded, _ := json.Marshal(values)
	return string(encoded)
}
