package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const sessionCookieName = "kdservice-sessionid"

func (c *HTTPClient) options() (transport.AuthOptions, error) {
	options, err := transport.ParseOptions("kingdee", c.config.ExtraConfigJSON)
	if err != nil {
		return options, fmt.Errorf("configuration_error: %v", err)
	}
	return options, nil
}

// login authenticates and keeps the session cookies for later calls.
func (c *HTTPClient) login(ctx context.Context) error {
	options, err := c.options()
	if err != nil {
		return err
	}
	if strings.TrimSpace(c.config.AccountID) == "" || strings.TrimSpace(c.credentials.Username) == "" {
		return errors.New("configuration_error: kingdee accountId and username are required")
	}
	mode := options.AuthMode
	if mode == "" {
		mode = "password"
		if c.config.AppKey != "" {
			mode = "app"
		}
	}
	payload := map[string]any{"acctID": c.config.AccountID, "username": c.credentials.Username, "lcid": options.LCID}
	endpoint := "Kingdee.BOS.WebApi.ServicesStub.AuthService."
	if mode == "app" {
		if strings.TrimSpace(c.config.AppKey) == "" || c.credentials.AppSecret == "" {
			return errors.New("configuration_error: kingdee appKey and appSecret are required for app authentication")
		}
		endpoint += "LoginByAppSecret.common.kdsvc"
		payload["appid"], payload["appsecret"] = c.config.AppKey, c.credentials.AppSecret
	} else {
		if c.credentials.Password == "" {
			return errors.New("configuration_error: kingdee password is required")
		}
		endpoint += "ValidateUser.common.kdsvc"
		payload["password"] = c.credentials.Password
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("configuration_error: could not encode kingdee credentials")
	}
	resp, err := transport.Login(ctx, c.httpClient, c.config.BaseURL, endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	var result struct {
		LoginResultType *int
		KDSVCSessionId  string
	}
	if json.Unmarshal(resp.Body, &result) != nil || result.LoginResultType == nil {
		return errors.New("invalid_response: kingdee did not return a login result")
	}
	if *result.LoginResultType != 1 {
		return fmt.Errorf("auth_failed: kingdee login rejected (result %d); check account, credentials and third-party authorization", *result.LoginResultType)
	}
	c.cookies = resp.Cookies
	if !hasCookie(c.cookies, sessionCookieName) && result.KDSVCSessionId != "" {
		c.cookies = append(c.cookies, &http.Cookie{Name: sessionCookieName, Value: result.KDSVCSessionId})
	}
	c.loggedIn = true
	return nil
}

func hasCookie(cookies []*http.Cookie, name string) bool {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return true
		}
	}
	return false
}

// invoke calls a DynamicFormService operation with the session, logging in
// first if needed. A lost session is re-established once and the call
// retried once.
func (c *HTTPClient) invoke(ctx context.Context, service, operation string, payload any) ([]byte, error) {
	if !c.loggedIn {
		if err := c.login(ctx); err != nil {
			return nil, err
		}
	}
	data, err := c.send(ctx, service, operation, payload)
	if err != nil {
		return nil, err
	}
	if !sessionLost(data) {
		return data, nil
	}
	if err := c.login(ctx); err != nil {
		return nil, err
	}
	if data, err = c.send(ctx, service, operation, payload); err != nil {
		return nil, err
	}
	if sessionLost(data) {
		return nil, fmt.Errorf("auth_failed: %s lost the kingdee session again after re-login", operation)
	}
	return data, nil
}

func (c *HTTPClient) send(ctx context.Context, service, operation string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("configuration_error: could not encode %s request", operation)
	}
	resp, err := transport.Do(ctx, c.httpClient, transport.Request{
		Method:      http.MethodPost,
		BaseURL:     c.config.BaseURL,
		Endpoint:    "Kingdee.BOS.WebApi.ServicesStub.DynamicFormService." + service + ".common.kdsvc",
		ContentType: "application/json",
		Body:        bytes.NewReader(body),
		Cookies:     c.cookies,
		MaxBytes:    transport.BusinessMaxBytes,
		Operation:   operation,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

type responseStatus struct {
	IsSuccess bool
	MsgCode   int
	Errors    []struct {
		Message string
	}
}

// statusOf finds Result.ResponseStatus in a WebAPI reply, which is either an
// object or, for ExecuteBillQuery errors, nested in arrays.
func statusOf(data []byte) (*responseStatus, bool) {
	var value any
	if json.Unmarshal(data, &value) != nil {
		return nil, false
	}
	for {
		list, ok := value.([]any)
		if !ok {
			break
		}
		if len(list) == 0 {
			return nil, false
		}
		value = list[0]
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	result, ok := object["Result"].(map[string]any)
	if !ok {
		return nil, false
	}
	raw, ok := result["ResponseStatus"]
	if !ok || raw == nil {
		return nil, false
	}
	encoded, _ := json.Marshal(raw)
	var status responseStatus
	if json.Unmarshal(encoded, &status) != nil {
		return nil, false
	}
	return &status, true
}

func sessionLost(data []byte) bool {
	status, ok := statusOf(data)
	return ok && !status.IsSuccess && status.MsgCode == 1
}

// remoteMessages joins Kingdee's error messages for display, truncated.
func remoteMessages(status *responseStatus) string {
	messages := make([]string, 0, len(status.Errors))
	for _, item := range status.Errors {
		if strings.TrimSpace(item.Message) != "" {
			messages = append(messages, item.Message)
		}
	}
	if len(messages) == 0 {
		return "no error message returned"
	}
	return transport.Truncate(strings.Join(messages, "; "), 200)
}
