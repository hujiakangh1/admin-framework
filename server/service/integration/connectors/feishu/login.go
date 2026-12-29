package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const userTokenEndpoint = "oauth/v3/token"

// wrongCodes mean that the login has to start again: the code is unknown, too
// old, used or for another app.
var wrongCodes = []int{20003, 20004, 20024, 20065}

// refusedUserCodes mean that Feishu does not let this person use the app.
var refusedUserCodes = []int{20008, 20010, 20021, 20022, 20023, 20066}

// IsWrongLoginCode reports whether a new login may succeed.
func IsWrongLoginCode(err error) bool { return slices.Contains(wrongCodes, transport.CodeOf(err)) }

// IsRefusedUser reports whether Feishu refused the person, not the app.
func IsRefusedUser(err error) bool { return slices.Contains(refusedUserCodes, transport.CodeOf(err)) }

// accountsURL is the login host that belongs to the API host.
func (c *HTTPClient) accountsURL() string {
	base, err := url.Parse(c.config.BaseURL)
	if err != nil {
		return c.config.BaseURL
	}
	if rest, ok := strings.CutPrefix(base.Host, "open."); ok {
		base.Host = "accounts." + rest
	}
	return base.String()
}

// LoginURL is the page that sends the person back to redirectURI with a code.
func (c *HTTPClient) LoginURL(redirectURI, state string) string {
	query := url.Values{"client_id": {c.config.AppKey}, "response_type": {"code"}, "redirect_uri": {redirectURI}, "state": {state}}
	return strings.TrimRight(c.accountsURL(), "/") + "/open-apis/authen/v1/authorize?" + query.Encode()
}

// LoginOpenID exchanges the code of a login for the open_id of the person. The
// access token of the person is used once and dropped.
func (c *HTTPClient) LoginOpenID(ctx context.Context, code, redirectURI string) (string, error) {
	const operation = "feishu login"
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {c.config.AppKey}, "client_secret": {c.credentials.AppSecret},
		"code": {code}, "redirect_uri": {redirectURI},
	}
	resp, err := transport.Do(ctx, c.httpClient, transport.Request{
		Method: http.MethodPost, BaseURL: c.accountsURL(), Endpoint: userTokenEndpoint,
		ContentType: "application/x-www-form-urlencoded", Body: strings.NewReader(form.Encode()),
		Operation: operation, ErrorBody: true,
	})
	r, ok := parseReply(resp.Body, err)
	switch {
	case !ok && err != nil:
		return "", err
	case !ok:
		return "", unexpectedResponse(operation)
	case r.code != 0:
		r.Msg = "" // it answers a request with the secret
		return "", c.replyError(r, transport.StatusOf(err), operation)
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(resp.Body, &token) != nil || token.AccessToken == "" {
		return "", unexpectedResponse(operation)
	}

	resp, err = transport.Do(ctx, c.httpClient, transport.Request{
		Method: http.MethodGet, BaseURL: c.config.BaseURL, Endpoint: apiPath + "authen/v1/user_info",
		Bearer: token.AccessToken, Operation: operation, ErrorBody: true,
	})
	r, ok = parseReply(resp.Body, err)
	switch {
	case !ok && err != nil:
		return "", err
	case !ok:
		return "", unexpectedResponse(operation)
	case r.code != 0:
		return "", c.replyError(r, transport.StatusOf(err), operation)
	}
	var user struct {
		OpenID string `json:"open_id"`
	}
	if json.Unmarshal(r.Data, &user) != nil || user.OpenID == "" {
		return "", unexpectedResponse(operation)
	}
	return user.OpenID, nil
}
