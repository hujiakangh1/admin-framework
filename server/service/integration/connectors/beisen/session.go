// Package beisen reads organizations and employees from the Beisen HR open
// platform. It never writes to Beisen.
package beisen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	tokenEndpoint = "token"
	businessPath  = "TenantBaseExternal/api/v5/"

	defaultTokenLife = 2 * time.Hour
	// tokenMargin renews a token before Beisen ends it.
	tokenMargin = 5 * time.Minute

	codeOK            = 200
	codeInternalError = 500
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
	return &HTTPClient{config: config, httpClient: httpClient, credentials: credentials, now: time.Now, turn: make(chan struct{}, 1)}
}

func connectionError(text string) error {
	return transport.WithClass(transport.ClassConnection, errors.New(text))
}

func unexpectedResponse(operation string) error {
	return transport.WithClass(transport.ClassTransient, fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
}

func (c *HTTPClient) options() (transport.AuthOptions, error) {
	options, err := transport.ParseOptions(integrationModel.SystemTypeBeisen, c.config.ExtraConfigJSON)
	if err != nil {
		return options, connectionError("configuration_error: " + err.Error())
	}
	return options, nil
}

// call sends one read request and decodes the whole response into out. A
// refused access token is renewed once and the request repeated once.
func (c *HTTPClient) call(ctx context.Context, endpoint, operation string, body map[string]any, out any) error {
	if _, err := c.options(); err != nil {
		return err
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return connectionError("configuration_error: could not encode " + operation + " request")
	}
	if err := c.wait(ctx, operation); err != nil {
		return err
	}
	defer func() { <-c.turn }()

	if c.accessToken == "" || !c.now().Before(c.tokenExpires) {
		if err := c.renewToken(ctx); err != nil {
			return err
		}
	}
	data, err := c.send(ctx, endpoint, operation, encoded)
	if transport.StatusOf(err) == http.StatusUnauthorized {
		if err := c.renewToken(ctx); err != nil {
			return err
		}
		if data, err = c.send(ctx, endpoint, operation, encoded); transport.StatusOf(err) == http.StatusUnauthorized {
			c.accessToken = ""
			return connectionError("auth_failed: beisen rejected the access token")
		}
	}
	if err != nil {
		return err
	}
	if err := checkCode(data, operation); err != nil {
		return err
	}
	if json.Unmarshal(data, out) != nil {
		return unexpectedResponse(operation)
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

func (c *HTTPClient) send(ctx context.Context, endpoint, operation string, body []byte) ([]byte, error) {
	resp, err := transport.Do(ctx, c.httpClient, transport.Request{
		BaseURL:     c.config.BaseURL,
		Endpoint:    businessPath + endpoint,
		ContentType: "application/json",
		Body:        bytes.NewReader(body),
		Bearer:      c.accessToken,
		MaxBytes:    transport.BusinessMaxBytes,
		Operation:   operation,
	})
	return resp.Body, err
}

// renewToken replaces the access token. The caller must have its turn.
func (c *HTTPClient) renewToken(ctx context.Context) error {
	c.accessToken = ""
	if strings.TrimSpace(c.config.AppKey) == "" || c.credentials.AppSecret == "" {
		return connectionError("configuration_error: beisen appKey and appSecret are required")
	}
	body, err := json.Marshal(map[string]string{"grant_type": "client_credentials", "app_key": c.config.AppKey, "app_secret": c.credentials.AppSecret})
	if err != nil {
		return connectionError("configuration_error: could not encode beisen credentials")
	}
	rejected := connectionError("auth_failed: beisen token request rejected; check the App Key and App Secret")
	resp, err := transport.Login(ctx, c.httpClient, c.config.BaseURL, tokenEndpoint, "application/json", bytes.NewReader(body))
	switch transport.StatusOf(err) {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return rejected
	}
	if err != nil {
		return err
	}
	var reply struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   Code   `json:"expires_in"`
	}
	if json.Unmarshal(resp.Body, &reply) != nil {
		return connectionError("invalid_response: beisen did not return a valid token response")
	}
	if strings.TrimSpace(reply.AccessToken) == "" {
		return rejected
	}
	life := defaultTokenLife
	if seconds, err := strconv.Atoi(string(reply.ExpiresIn)); err == nil && seconds > 0 {
		life = time.Duration(seconds) * time.Second
	}
	c.accessToken = reply.AccessToken
	c.tokenExpires = c.now().Add(max(life-tokenMargin, life/2))
	return nil
}

func checkCode(data []byte, operation string) error {
	var envelope struct {
		Code    Code   `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return unexpectedResponse(operation)
	}
	code, err := strconv.Atoi(string(envelope.Code))
	switch {
	case err != nil:
		return unexpectedResponse(operation)
	case code == codeOK:
		return nil
	case code == codeInternalError:
		return &transport.Error{Class: transport.ClassTransient, Code: code, Err: fmt.Errorf("remote_error: %s failed (code %d)", operation, code)}
	default:
		return &transport.Error{Class: transport.ClassRejected, Code: code, Err: fmt.Errorf("remote_error: %s rejected (code %d): %s", operation, code, transport.Truncate(envelope.Message, 200))}
	}
}
