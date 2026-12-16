package lingxing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	codeTokenExpired  = 2001003
	codeRateLimited   = 3001008
	codeRateLimitedV2 = 103
)

type tokenResponse struct {
	Code json.Number `json:"code"`
	Data struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	} `json:"data"`
}

// fetchToken obtains a fresh access token with the app credentials.
func (c *HTTPClient) fetchToken(ctx context.Context) error {
	if strings.TrimSpace(c.config.AppKey) == "" || c.credentials.AppSecret == "" {
		return errors.New("configuration_error: lingxing appKey and appSecret are required")
	}
	return c.requestToken(ctx, "api/auth-server/oauth/access-token", map[string]string{"appId": c.config.AppKey, "appSecret": c.credentials.AppSecret}, "token request")
}

// refresh renews the access token, falling back to a fresh token when the
// refresh token is missing or rejected.
func (c *HTTPClient) refresh(ctx context.Context) error {
	if c.refreshToken != "" {
		if err := c.requestToken(ctx, "api/auth-server/oauth/refresh", map[string]string{"appId": c.config.AppKey, "refreshToken": c.refreshToken}, "token refresh"); err == nil {
			return nil
		}
	}
	return c.fetchToken(ctx)
}

func (c *HTTPClient) requestToken(ctx context.Context, endpoint string, fields map[string]string, what string) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, name := range []string{"appId", "appSecret", "refreshToken"} {
		value, ok := fields[name]
		if !ok {
			continue
		}
		if err := writer.WriteField(name, value); err != nil {
			return errors.New("configuration_error: could not encode lingxing credentials")
		}
	}
	if err := writer.Close(); err != nil {
		return errors.New("configuration_error: could not encode lingxing credentials")
	}
	data, err := transport.Post(ctx, c.httpClient, c.config.BaseURL, endpoint, writer.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	var result tokenResponse
	if json.Unmarshal(data, &result) != nil {
		return errors.New("invalid_response: lingxing did not return a valid token response")
	}
	code, err := result.Code.Int64()
	if err != nil {
		return errors.New("invalid_response: lingxing did not return a status code")
	}
	if code != 200 {
		return fmt.Errorf("auth_failed: lingxing %s rejected (code %d); check app credentials and IP allowlist", what, code)
	}
	if strings.TrimSpace(result.Data.AccessToken) == "" {
		return errors.New("invalid_response: lingxing returned an empty access token")
	}
	c.accessToken, c.refreshToken = result.Data.AccessToken, result.Data.RefreshToken
	return nil
}

type callEnvelope struct {
	Code json.Number `json:"code"`
	Msg  string      `json:"msg"`
}

// rateLimitBackoff bounds retries of a rate-limited request.
var rateLimitBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// call sends one signed business request and decodes the whole response
// into out. An expired token is refreshed once and the request retried once;
// a rate-limited request is retried a bounded number of times with backoff.
func (c *HTTPClient) call(ctx context.Context, endpoint, operation string, body map[string]any, out any) error {
	if c.accessToken == "" {
		if err := c.fetchToken(ctx); err != nil {
			return err
		}
	}
	data, code, msg, err := c.send(ctx, endpoint, operation, body)
	if err != nil {
		return err
	}
	if code == codeTokenExpired {
		if err := c.refresh(ctx); err != nil {
			return err
		}
		if data, code, msg, err = c.send(ctx, endpoint, operation, body); err != nil {
			return err
		}
	}
	for attempt := 0; isRateLimited(code) && attempt < len(rateLimitBackoff); attempt++ {
		sleep := c.sleep
		if sleep == nil {
			sleep = sleepContext
		}
		if err := sleep(ctx, rateLimitBackoff[attempt]); err != nil {
			return fmt.Errorf("request_canceled: %s canceled", operation)
		}
		if data, code, msg, err = c.send(ctx, endpoint, operation, body); err != nil {
			return err
		}
	}
	switch {
	case code == 0 || code == 200:
	case code == codeTokenExpired:
		return fmt.Errorf("auth_failed: lingxing %s rejected an expired access token after refresh", operation)
	case isRateLimited(code):
		return fmt.Errorf("rate_limited: %s was rate limited; it will be retried later", operation)
	default:
		return fmt.Errorf("remote_error: %s rejected (code %d): %s", operation, code, transport.Truncate(msg, 200))
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("invalid_response: %s returned an unexpected response", operation)
	}
	return nil
}

func isRateLimited(code int64) bool {
	return code == codeRateLimited || code == codeRateLimitedV2
}

func (c *HTTPClient) send(ctx context.Context, endpoint, operation string, body map[string]any) ([]byte, int64, string, error) {
	if body == nil {
		body = map[string]any{}
	}
	now := c.now
	if now == nil {
		now = time.Now
	}
	timestamp := now().Unix()
	params := map[string]any{"app_key": c.config.AppKey, "access_token": c.accessToken, "timestamp": timestamp}
	for key, value := range body {
		params[key] = value
	}
	signature, err := sign(params, c.config.AppKey)
	if err != nil {
		return nil, 0, "", err
	}
	encoded, err := marshalCompact(body)
	if err != nil {
		return nil, 0, "", fmt.Errorf("configuration_error: could not encode %s request", operation)
	}
	query := url.Values{
		"app_key":      {c.config.AppKey},
		"access_token": {c.accessToken},
		"timestamp":    {strconv.FormatInt(timestamp, 10)},
		"sign":         {signature},
	}
	resp, err := transport.Do(ctx, c.httpClient, transport.Request{
		Method:      http.MethodPost,
		BaseURL:     c.config.BaseURL,
		Endpoint:    endpoint,
		Query:       query,
		ContentType: "application/json",
		Body:        strings.NewReader(encoded),
		MaxBytes:    transport.BusinessMaxBytes,
		Operation:   operation,
	})
	if err != nil {
		return nil, 0, "", err
	}
	var envelope callEnvelope
	if json.Unmarshal(resp.Body, &envelope) != nil {
		return nil, 0, "", fmt.Errorf("invalid_response: %s returned an unexpected response", operation)
	}
	code, err := envelope.Code.Int64()
	if err != nil {
		return nil, 0, "", fmt.Errorf("invalid_response: %s did not return a status code", operation)
	}
	return resp.Body, code, envelope.Msg, nil
}
