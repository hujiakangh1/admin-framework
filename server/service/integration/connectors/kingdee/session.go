package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const sessionCookieName = "kdservice-sessionid"

const queryService = "ExecuteBillQuery"

// Kingdee WebAPI MsgCode values that change what the caller may do next.
const (
	codeSessionLost     = 1
	codeException       = 4
	codeDatabaseFailed  = 6
	codeNetworkControl  = 13 // the document is locked by another user
	codeCallLimit       = 14
	codeAdminNotAllowed = 15
)

func (c *HTTPClient) options() (transport.AuthOptions, error) {
	options, err := transport.ParseOptions("kingdee", c.config.ExtraConfigJSON)
	if err != nil {
		return options, transport.WithClass(transport.ClassConnection, fmt.Errorf("configuration_error: %v", err))
	}
	return options, nil
}

// BeisenIDField is the custom field that holds the Beisen ID on every form of
// this account. Each account names its custom fields itself.
func (c *HTTPClient) BeisenIDField() (string, error) {
	options, err := c.options()
	if err == nil && options.BeisenIDField == "" {
		err = transport.WithClass(transport.ClassConnection, errors.New("configuration_error: 金蝶连接没有填写“北森 ID 字段”"))
	}
	return options.BeisenIDField, err
}

// ApprovalNoField is the custom field that holds the Feishu approval number on
// every form that is created from an approval.
func (c *HTTPClient) ApprovalNoField() (string, error) {
	options, err := c.options()
	if err == nil && options.ApprovalNoField == "" {
		err = transport.WithClass(transport.ClassConnection, errors.New("configuration_error: 金蝶连接没有填写“飞书审批编号字段”"))
	}
	return options.ApprovalNoField, err
}

// login authenticates and keeps the session cookies for later calls. The
// caller must have its turn.
func (c *HTTPClient) login(ctx context.Context) error {
	options, err := c.options()
	if err != nil {
		return err
	}
	if strings.TrimSpace(c.config.AccountID) == "" || strings.TrimSpace(c.credentials.Username) == "" {
		return transport.WithClass(transport.ClassConnection, errors.New("configuration_error: kingdee accountId and username are required"))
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
			return transport.WithClass(transport.ClassConnection, errors.New("configuration_error: kingdee appKey and appSecret are required for app authentication"))
		}
		endpoint += "LoginByAppSecret.common.kdsvc"
		payload["appid"], payload["appsecret"] = c.config.AppKey, c.credentials.AppSecret
	} else {
		if c.credentials.Password == "" {
			return transport.WithClass(transport.ClassConnection, errors.New("configuration_error: kingdee password is required"))
		}
		endpoint += "ValidateUser.common.kdsvc"
		payload["password"] = c.credentials.Password
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return transport.WithClass(transport.ClassConnection, errors.New("configuration_error: could not encode kingdee credentials"))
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
		return transport.WithClass(transport.ClassConnection, errors.New("invalid_response: kingdee did not return a login result"))
	}
	if *result.LoginResultType != 1 {
		return transport.WithClass(transport.ClassConnection, fmt.Errorf("auth_failed: kingdee login rejected (result %d); check account, credentials and third-party authorization", *result.LoginResultType))
	}
	c.cookies = resp.Cookies
	if !hasCookie(c.cookies, sessionCookieName) && result.KDSVCSessionId != "" {
		c.cookies = append(c.cookies, &http.Cookie{Name: sessionCookieName, Value: result.KDSVCSessionId})
	}
	c.loggedIn = true
	c.logins.Add(1)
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
	if err := c.wait(ctx, operation); err != nil {
		return nil, err
	}
	defer c.done()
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
		return nil, transport.WithClass(transport.ClassConnection, fmt.Errorf("auth_failed: %s lost the kingdee session again after re-login", operation))
	}
	return data, nil
}

func (c *HTTPClient) send(ctx context.Context, service, operation string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, transport.WithClass(transport.ClassRejected, fmt.Errorf("configuration_error: could not encode %s request", operation))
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
		Write:       service != queryService,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

type responseStatus struct {
	IsSuccess bool
	MsgCode   int
	Errors    []statusError
}

type statusError struct{ Message string }

// UnmarshalJSON also accepts quoted IsSuccess and MsgCode values, which some
// Kingdee replies use. An unreadable MsgCode or Errors is dropped instead of
// failing, so that a failure is never mistaken for a missing status.
func (s *responseStatus) UnmarshalJSON(data []byte) error {
	var raw struct {
		IsSuccess any
		MsgCode   any
		Errors    json.RawMessage
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*s = responseStatus{IsSuccess: strings.EqualFold(fmt.Sprint(raw.IsSuccess), "true")}
	if code, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(raw.MsgCode))); err == nil {
		s.MsgCode = code
	}
	if json.Unmarshal(raw.Errors, &s.Errors) != nil {
		s.Errors = nil
	}
	return nil
}

// rejection turns an unsuccessful status into a classified error. For a write,
// Kingdee's generic failures leave open whether the document was saved.
func rejection(status *responseStatus, operation string, write bool) error {
	class := transport.ClassRejected
	switch status.MsgCode {
	case codeNetworkControl, codeCallLimit:
		class = transport.ClassTransient
	case codeException, codeDatabaseFailed:
		class = lostReply(write)
	case codeSessionLost, codeAdminNotAllowed:
		class = transport.ClassConnection
	}
	return &transport.Error{Class: class, Code: status.MsgCode, Err: fmt.Errorf("remote_error: %s failed: %s", operation, remoteMessages(status))}
}

// lostReply classifies a reply that does not say whether the call took effect.
func lostReply(write bool) transport.Class {
	if write {
		return transport.ClassUnknown
	}
	return transport.ClassTransient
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
	return ok && !status.IsSuccess && status.MsgCode == codeSessionLost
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
