// Package feishu reads approvals, employee numbers and departments from the
// Feishu open platform and signs people in. It never writes to Feishu.
package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	apiPath       = "open-apis/"
	tokenEndpoint = "auth/v3/tenant_access_token/internal"
	jsonContent   = "application/json; charset=utf-8"

	defaultTokenLife = 2 * time.Hour
	// tokenMargin renews a token before Feishu ends it.
	tokenMargin = 5 * time.Minute
)

// Feishu error codes. The whole 99991xxx range is about the app or its access.
const (
	platformCodeStart = 99991000
	platformCodeEnd   = 99992000
)

var (
	invalidTokenCodes = []int{99991663, 99991665}
	// Rate limits first, then internal errors that Feishu asks to retry.
	transientCodes = []int{99991400, 1000004, 1000005, 2200, 5000, 1395001, 40003}

	linkPattern = regexp.MustCompile(`https?://\S+`)
)

type HTTPClient struct {
	config      integrationModel.KingdeeLingxingConfig
	httpClient  *http.Client
	credentials transport.Credentials
	now         func() time.Time

	// turn holds one token, so one request runs at a time and calls share the
	// access token safely.
	turn         chan struct{}
	accessToken  string
	tokenExpires time.Time
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	config.AppKey = strings.TrimSpace(config.AppKey)
	return &HTTPClient{config: config, httpClient: httpClient, credentials: credentials, now: time.Now, turn: make(chan struct{}, 1)}
}

// TestConnection proves the App ID and App Secret only. Feishu checks the
// permissions of the app on each business request.
func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if err := c.wait(ctx, "feishu token"); err != nil {
		return err
	}
	defer func() { <-c.turn }()
	return c.renewToken(ctx)
}

type request struct {
	method, endpoint, operation string // endpoint is relative to open-apis/
	query                       url.Values
	body                        any // nil sends no body
}

// call sends one read request and decodes the data of the reply into data. A
// refused access token is renewed once and the request repeated once.
func (c *HTTPClient) call(ctx context.Context, r request, data any) error {
	var body []byte
	if r.body != nil {
		var err error
		if body, err = json.Marshal(r.body); err != nil {
			return connectionError("configuration_error: could not encode " + r.operation + " request")
		}
	}
	if err := c.wait(ctx, r.operation); err != nil {
		return err
	}
	defer func() { <-c.turn }()

	if c.accessToken == "" || !c.now().Before(c.tokenExpires) {
		if err := c.renewToken(ctx); err != nil {
			return err
		}
	}
	reply, err := c.send(ctx, r, body)
	if tokenRefused(err) {
		if err := c.renewToken(ctx); err != nil {
			return err
		}
		if reply, err = c.send(ctx, r, body); tokenRefused(err) {
			c.accessToken = ""
			return connectionError("auth_failed: feishu rejected the access token")
		}
	}
	if err != nil {
		return err
	}
	if len(reply) == 0 || string(reply) == "null" || json.Unmarshal(reply, data) != nil {
		return unexpectedResponse(r.operation)
	}
	return nil
}

// wait blocks until it is this caller's turn.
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

// send returns the data of a successful reply.
func (c *HTTPClient) send(ctx context.Context, r request, body []byte) (json.RawMessage, error) {
	message := transport.Request{
		Method:    r.method,
		BaseURL:   c.config.BaseURL,
		Endpoint:  apiPath + r.endpoint,
		Query:     r.query,
		Bearer:    c.accessToken,
		MaxBytes:  transport.BusinessMaxBytes,
		Operation: r.operation,
		ErrorBody: true,
	}
	if body != nil {
		message.ContentType = jsonContent
		message.Body = bytes.NewReader(body)
	}
	resp, err := transport.Do(ctx, c.httpClient, message)
	reply, ok := parseReply(resp.Body, err)
	switch {
	case !ok && err != nil:
		return nil, err
	case !ok:
		return nil, unexpectedResponse(r.operation)
	case reply.code != 0:
		return nil, c.replyError(reply, transport.StatusOf(err), r.operation)
	}
	return reply.Data, nil
}

type reply struct {
	code  int
	Code  *int            `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Token string          `json:"tenant_access_token"`
	Life  int64           `json:"expire"`
}

// parseReply reports whether body is a reply of Feishu that explains err. A
// server failure and a refusal without an error code are described by err.
func parseReply(body []byte, err error) (reply, bool) {
	var r reply
	if json.Unmarshal(body, &r) != nil || r.Code == nil {
		return reply{}, false
	}
	r.code = *r.Code
	if err != nil && (r.code == 0 || transport.StatusOf(err) >= http.StatusInternalServerError) {
		return reply{}, false
	}
	return r, true
}

// replyError classifies a refused request by its error code, because Feishu
// uses the HTTP status 400 for almost everything.
func (c *HTTPClient) replyError(r reply, status int, operation string) error {
	class, verb := transport.ClassRejected, "rejected"
	switch {
	case status == http.StatusTooManyRequests, status == http.StatusRequestTimeout, slices.Contains(transientCodes, r.code):
		return &transport.Error{Class: transport.ClassTransient, Code: r.code, Status: status, Err: fmt.Errorf("remote_error: %s failed (code %d)", operation, r.code)}
	case status == http.StatusUnauthorized, r.code >= platformCodeStart && r.code < platformCodeEnd:
		class, verb = transport.ClassConnection, "denied"
	}
	// The message names missing permissions, but also links to the app.
	msg := linkPattern.ReplaceAllString(r.Msg, "")
	msg = transport.Truncate(strings.ReplaceAll(msg, c.config.AppKey, "****"), 200)
	return &transport.Error{Class: class, Code: r.code, Status: status, Err: fmt.Errorf("remote_error: %s %s (code %d): %s", operation, verb, r.code, msg)}
}

func tokenRefused(err error) bool {
	return slices.Contains(invalidTokenCodes, transport.CodeOf(err))
}

// renewToken replaces the access token. The caller must have its turn.
func (c *HTTPClient) renewToken(ctx context.Context) error {
	c.accessToken = ""
	if c.config.AppKey == "" || c.credentials.AppSecret == "" {
		return connectionError("configuration_error: feishu App ID and App Secret are required")
	}
	body, err := json.Marshal(map[string]string{"app_id": c.config.AppKey, "app_secret": c.credentials.AppSecret})
	if err != nil {
		return connectionError("configuration_error: could not encode feishu token request")
	}
	const operation = "feishu token"
	resp, err := transport.Do(ctx, c.httpClient, transport.Request{
		BaseURL:     c.config.BaseURL,
		Endpoint:    apiPath + tokenEndpoint,
		ContentType: jsonContent,
		Body:        bytes.NewReader(body),
		Operation:   operation,
		ErrorBody:   true,
	})
	r, ok := parseReply(resp.Body, err)
	switch {
	case err != nil && !refusesApp(transport.StatusOf(err)):
		return err // a wrong address must not read as a wrong secret
	case !ok && err == nil:
		return unexpectedResponse(operation)
	case slices.Contains(transientCodes, r.code):
		return c.replyError(r, transport.StatusOf(err), operation)
	case r.code != 0:
		return refusedApp(fmt.Sprintf(" (code %d)", r.code))
	case !ok || strings.TrimSpace(r.Token) == "":
		return refusedApp("")
	}
	life := defaultTokenLife
	if r.Life > 0 {
		life = time.Duration(r.Life) * time.Second
	}
	c.accessToken = r.Token
	c.tokenExpires = c.now().Add(max(life-tokenMargin, life/2))
	return nil
}

func refusesApp(status int) bool {
	return status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden
}

// refusedApp never quotes the reply: it answers a request with the secret.
func refusedApp(code string) error {
	return connectionError("auth_failed: feishu rejected the app" + code + "; check the App ID, App Secret and app settings")
}

func connectionError(text string) error {
	return transport.WithClass(transport.ClassConnection, errors.New(text))
}

func unexpectedResponse(operation string) error {
	return transport.WithClass(transport.ClassTransient, fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
}
