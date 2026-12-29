package feishu

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const (
	ok           = `{"code":0,"msg":"success","data":{}}`
	testEndpoint = "POST x/v1/get"
)

func send(c *HTTPClient) error {
	return c.call(context.Background(), request{method: http.MethodPost, endpoint: "x/v1/get", operation: "feishu test", body: map[string]any{"a": 1}}, &struct{}{})
}

func TestTokenIsReusedUntilItExpires(t *testing.T) {
	fake := newFake(t)
	fake.reply(testEndpoint, ok)
	client := fake.client()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	client.now = func() time.Time { return now }
	require.NoError(t, send(client))
	now = now.Add(time.Hour)
	require.NoError(t, send(client))
	require.Len(t, fake.tokenCalls, 1)
	now = now.Add(56 * time.Minute)
	require.NoError(t, send(client))
	require.Len(t, fake.tokenCalls, 2)
	require.Equal(t, []string{"Bearer private-token-1", "Bearer private-token-1", "Bearer private-token-2"}, fake.auth())
}

func TestTokenWithoutALifetime(t *testing.T) {
	fake := newFake(t)
	fake.tokenReply = `{"code":0,"tenant_access_token":"t"}`
	fake.reply(testEndpoint, ok)
	client := fake.client()
	require.NoError(t, send(client))
	require.NoError(t, send(client))
	require.Len(t, fake.tokenCalls, 1)
}

func TestTokenRequestBody(t *testing.T) {
	fake := newFake(t)
	require.NoError(t, fake.client().TestConnection(context.Background()))
	require.Equal(t, []map[string]any{{"app_id": "cli_test_app", "app_secret": "private-secret"}}, fake.tokenCalls)
	require.Empty(t, fake.calls)
}

func TestInvalidTokenIsRenewedOnce(t *testing.T) {
	for _, code := range []int{99991663, 99991665} {
		refused := fmt.Sprintf(`HTTP 400 {"code":%d,"msg":"Invalid access token"}`, code)
		fake := newFake(t)
		fake.reply(testEndpoint, refused, ok)
		require.NoError(t, send(fake.client()))
		require.Len(t, fake.tokenCalls, 2)
		require.Equal(t, []string{"Bearer private-token-1", "Bearer private-token-2"}, fake.auth())
		require.Equal(t, fake.calls[0].body, fake.calls[1].body)

		fake = newFake(t)
		fake.reply(testEndpoint, refused)
		err := send(fake.client())
		require.EqualError(t, err, "auth_failed: feishu rejected the access token")
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
		require.Len(t, fake.calls, 2)
	}
}

func TestResponseCodes(t *testing.T) {
	for _, tc := range []struct {
		reply string
		class transport.Class
		code  int
		text  string
	}{
		{reply: ok},
		{`HTTP 429 {"code":99991400,"msg":"limit"}`, transport.ClassTransient, 99991400, "remote_error: feishu test failed (code 99991400)"},
		{`HTTP 400 {"code":99991400,"msg":"limit"}`, transport.ClassTransient, 99991400, "remote_error: feishu test failed (code 99991400)"},
		{`HTTP 429 {"code":1,"msg":"x"}`, transport.ClassTransient, 1, "remote_error: feishu test failed (code 1)"},
		{`HTTP 408 {"code":1,"msg":"x"}`, transport.ClassTransient, 1, "remote_error: feishu test failed (code 1)"},
		{`HTTP 400 {"code":1000004,"msg":"method rate limited"}`, transport.ClassTransient, 1000004, "remote_error: feishu test failed (code 1000004)"},
		{`HTTP 400 {"code":1000005,"msg":"app rate limited"}`, transport.ClassTransient, 1000005, "remote_error: feishu test failed (code 1000005)"},
		{`HTTP 400 {"code":2200,"msg":"internal error"}`, transport.ClassTransient, 2200, "remote_error: feishu test failed (code 2200)"},
		{`HTTP 400 {"code":5000,"msg":"internal error"}`, transport.ClassTransient, 5000, "remote_error: feishu test failed (code 5000)"},
		{`HTTP 400 {"code":1395001,"msg":"x"}`, transport.ClassTransient, 1395001, "remote_error: feishu test failed (code 1395001)"},
		{`HTTP 400 {"code":40003,"msg":"x"}`, transport.ClassTransient, 40003, "remote_error: feishu test failed (code 40003)"},
		{`HTTP 403 {"code":99991672,"msg":"Access denied. [approval:approval:readonly] https://open.feishu.cn/app/cli_test_app/auth?q=x cli_test_app"}`, transport.ClassConnection, 99991672, "remote_error: feishu test denied (code 99991672): Access denied. [approval:approval:readonly] ****"},
		{`HTTP 401 {"code":42008,"msg":"tenant id is invalid"}`, transport.ClassConnection, 42008, "remote_error: feishu test denied (code 42008): tenant id is invalid"},
		{`HTTP 400 {"code":1390003,"msg":"instance code\nnot found"}`, transport.ClassRejected, 1390003, "remote_error: feishu test rejected (code 1390003): instance code not found"},
		{`HTTP 403 {"code":1390009,"msg":"no operation permission"}`, transport.ClassRejected, 1390009, "remote_error: feishu test rejected (code 1390009): no operation permission"},
		{`{"code":1390001,"msg":"param is invalid"}`, transport.ClassRejected, 1390001, "remote_error: feishu test rejected (code 1390001): param is invalid"},
		{`HTTP 502 {"code":1390001,"msg":"x"}`, transport.ClassTransient, 0, "remote_error: feishu test endpoint returned HTTP 502"},
		{`HTTP 403 <html>`, transport.ClassConnection, 0, "remote_error: feishu test endpoint returned HTTP 403"},
		{`HTTP 403 {"code":0}`, transport.ClassConnection, 0, "remote_error: feishu test endpoint returned HTTP 403"},
		{`{"data":{}}`, transport.ClassTransient, 0, "invalid_response: feishu test returned an unexpected response"},
		{`{"code":0,"data":null}`, transport.ClassTransient, 0, "invalid_response: feishu test returned an unexpected response"},
		{`<html>`, transport.ClassTransient, 0, "invalid_response: feishu test returned an unexpected response"},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			fake := newFake(t)
			fake.reply(testEndpoint, tc.reply)
			err := send(fake.client())
			if tc.text == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.text)
			require.Equal(t, tc.class, transport.ClassOf(err))
			require.Equal(t, tc.code, transport.CodeOf(err))
		})
	}
}

func TestRefusedCredentials(t *testing.T) {
	const refused = "auth_failed: feishu rejected the app%s; check the App ID, App Secret and app settings"
	for reply, code := range map[string]string{
		`{"code":10014,"msg":"private-secret"}`:             " (code 10014)",
		`HTTP 400 {"code":99991401,"msg":"private-secret"}`: " (code 99991401)",
		`HTTP 400 private-secret`:                           "",
		`{"code":0}`:                                        "",
	} {
		fake := newFake(t)
		fake.tokenReply = reply
		fake.reply(testEndpoint, ok)
		err := send(fake.client())
		require.EqualError(t, err, fmt.Sprintf(refused, code), reply)
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
		require.Equal(t, err, fake.client().TestConnection(context.Background()))
		require.Empty(t, fake.calls)
	}
	for _, reply := range []string{`HTTP 503 private-secret`, `HTTP 400 {"code":99991400,"msg":"private-secret"}`, `HTTP 429 {"code":1,"msg":"private-secret"}`, `HTTP 400 {"code":1000004,"msg":"private-secret"}`, `<html>private</html>`} {
		fake := newFake(t)
		fake.tokenReply = reply
		fake.reply(testEndpoint, ok)
		err := send(fake.client())
		require.Equal(t, transport.ClassTransient, transport.ClassOf(err), reply)
		require.NotContains(t, err.Error(), "private")
		require.Empty(t, fake.calls)
	}
}

func TestWrongAddress(t *testing.T) {
	for _, reply := range []string{"HTTP 404 private", `HTTP 404 {"code":404,"msg":"private"}`} {
		fake := newFake(t)
		fake.tokenReply = reply
		err := fake.client().TestConnection(context.Background())
		require.EqualError(t, err, "remote_error: feishu token endpoint returned HTTP 404")
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	}
}

func TestMissingCredentials(t *testing.T) {
	for _, appID := range []string{" ", "cli_test_app"} {
		fake := newFake(t)
		credentials := transport.Credentials{AppSecret: "private-secret"}
		if appID != " " {
			credentials.AppSecret = ""
		}
		config := integrationModel.KingdeeLingxingConfig{BaseURL: fake.server.URL, AppKey: appID}
		err := NewHTTPClient(config, fake.server.Client(), credentials).TestConnection(context.Background())
		require.EqualError(t, err, "configuration_error: feishu App ID and App Secret are required")
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
		require.Empty(t, fake.tokenCalls)
	}
}

func TestQueuedCallCanBeCanceled(t *testing.T) {
	fake := newFake(t)
	started, release := make(chan struct{}), make(chan struct{})
	fake.handlers[testEndpoint] = func(recorded) string { close(started); <-release; return ok }
	client := fake.client()
	first := make(chan error, 1)
	go func() { first <- send(client) }()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	begin := time.Now()
	err := client.TestConnection(ctx)
	require.EqualError(t, err, "network_timeout: feishu token timed out")
	require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
	require.Less(t, time.Since(begin), time.Second)
	close(release)
	require.NoError(t, <-first)
}
