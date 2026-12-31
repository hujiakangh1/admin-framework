package kingdee

import (
	"context"
	"errors"
	"net/http"
	"path"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// ErrReadOnly is the reason why a read-only client did not send a request.
var ErrReadOnly = errors.New("read_only: this kingdee client may only log in and query")

// readOnlyEndpoints are the only requests a read-only client sends.
var readOnlyEndpoints = map[string]bool{
	"Kingdee.BOS.WebApi.ServicesStub.AuthService.LoginByAppSecret.common.kdsvc":            true,
	"Kingdee.BOS.WebApi.ServicesStub.AuthService.ValidateUser.common.kdsvc":                true,
	"Kingdee.BOS.WebApi.ServicesStub.DynamicFormService." + queryService + ".common.kdsvc": true,
}

// ReadOnly can query Kingdee and nothing else. The check sits below the HTTP
// client, so a write is stopped before it leaves the process.
type ReadOnly struct{ client *HTTPClient }

// NewReadOnly takes the same arguments as NewHTTPClient.
func NewReadOnly(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials transport.Credentials) *ReadOnly {
	guarded := http.Client{Timeout: 30 * time.Second}
	if httpClient != nil {
		guarded = *httpClient
	}
	guarded.Transport = readOnlyTransport{next: guarded.Transport}
	return &ReadOnly{client: NewHTTPClient(config, &guarded, credentials)}
}

// Query is HTTPClient.Query.
func (r *ReadOnly) Query(ctx context.Context, q BillQuery) ([][]any, error) {
	return r.client.Query(ctx, q)
}

type readOnlyTransport struct{ next http.RoundTripper }

func (t readOnlyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodPost || !readOnlyEndpoints[path.Base(r.URL.Path)] {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, ErrReadOnly
	}
	if t.next == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	return t.next.RoundTrip(r)
}
