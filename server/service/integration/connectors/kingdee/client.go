package kingdee

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

type HTTPClient struct {
	config      integrationModel.KingdeeLingxingConfig
	httpClient  *http.Client
	credentials transport.Credentials

	// turn holds one token, so one request runs at a time: calls share the
	// session, and Kingdee writes must not run in parallel.
	turn chan struct{}
	// Session state lives as long as the client.
	cookies  []*http.Cookie
	loggedIn bool
	logins   atomic.Int32
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials ...transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := &HTTPClient{config: config, httpClient: httpClient, turn: make(chan struct{}, 1)}
	if len(credentials) > 0 {
		client.credentials = credentials[0]
	}
	return client
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if err := c.wait(ctx, "authentication check"); err != nil {
		return err
	}
	defer c.done()
	return c.login(ctx)
}

// wait blocks until it is this caller's turn; done ends the turn. Nothing has
// been sent when waiting fails, so the error is transient even for a write.
func (c *HTTPClient) wait(ctx context.Context, operation string) error {
	select {
	case c.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return transport.WithClass(transport.ClassTransient, fmt.Errorf("network_timeout: %s timed out", operation))
		}
		return transport.WithClass(transport.ClassTransient, fmt.Errorf("request_canceled: %s canceled", operation))
	}
}

func (c *HTTPClient) done() { <-c.turn }

// LoginCount returns how often the client has logged in. More than once means
// Kingdee ended its session in between.
func (c *HTTPClient) LoginCount() int { return int(c.logins.Load()) }
