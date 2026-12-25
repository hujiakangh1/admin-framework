package beisen

import (
	"context"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const ok = `{"code":"200","data":[]}`

type anyReply struct{ Data any }

func send(c *HTTPClient) error {
	return c.call(context.Background(), "X/Get", "beisen test", map[string]any{"a": 1}, &anyReply{})
}

func TestTokenIsReusedUntilItExpires(t *testing.T) {
	fake := newFake(t)
	fake.reply("X/Get", ok)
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
	require.Equal(t, []string{"Bearer private-token-1", "Bearer private-token-1", "Bearer private-token-2"}, fake.auth)
}

func TestExpiredTokenIsRenewedOnce(t *testing.T) {
	fake := newFake(t)
	fake.reply("X/Get", "HTTP 401", ok)
	require.NoError(t, send(fake.client()))
	require.Len(t, fake.tokenCalls, 2)
	require.Equal(t, []string{"Bearer private-token-1", "Bearer private-token-2"}, fake.auth)
	require.Equal(t, fake.bodies["X/Get"][0], fake.bodies["X/Get"][1])

	fake = newFake(t)
	fake.reply("X/Get", "HTTP 401")
	err := send(fake.client())
	require.EqualError(t, err, "auth_failed: beisen rejected the access token")
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	require.Len(t, fake.auth, 2)
}

func TestTokenRequestBody(t *testing.T) {
	fake := newFake(t)
	fake.reply("X/Get", ok)
	require.NoError(t, send(fake.client()))
	require.Equal(t, []map[string]any{{"grant_type": "client_credentials", "app_key": "app-1", "app_secret": "private-secret"}}, fake.tokenCalls)
}

func TestTokenWithoutALifetime(t *testing.T) {
	for _, reply := range []string{`{"access_token":"t"}`, `{"access_token":"t","expires_in":null}`, `{"access_token":"t","expires_in":"7200"}`} {
		fake := newFake(t)
		fake.tokenReply = reply
		fake.reply("X/Get", ok)
		client := fake.client()
		require.NoError(t, send(client))
		require.NoError(t, send(client))
		require.Len(t, fake.tokenCalls, 1, reply)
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
		{reply: `{"code":200,"data":[]}`},
		{`{"code":"417","message":"参数\n异常"}`, transport.ClassRejected, 417, "remote_error: beisen test rejected (code 417): 参数 异常"},
		{`{"code":"500","message":"内部细节"}`, transport.ClassTransient, 500, "remote_error: beisen test failed (code 500)"},
		{`{"code":403,"message":"没有权限"}`, transport.ClassRejected, 403, "remote_error: beisen test rejected (code 403): 没有权限"},
		{`{"data":[]}`, transport.ClassTransient, 0, "invalid_response: beisen test returned an unexpected response"},
		{`{"code":"ok"}`, transport.ClassTransient, 0, "invalid_response: beisen test returned an unexpected response"},
		{`<html>`, transport.ClassTransient, 0, "invalid_response: beisen test returned an unexpected response"},
		{`HTTP 429`, transport.ClassTransient, 0, "remote_error: beisen test endpoint returned HTTP 429"},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			fake := newFake(t)
			fake.reply("X/Get", tc.reply)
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

func TestErrorsHideCredentials(t *testing.T) {
	for _, reply := range []string{`HTTP 400 private-secret`, `HTTP 401 private-secret`, `HTTP 403 private-secret`, `{"error":"private-secret"}`, `{"access_token":" "}`} {
		fake := newFake(t)
		fake.tokenReply = reply
		fake.reply("X/Get", ok)
		err := send(fake.client())
		require.EqualError(t, err, "auth_failed: beisen token request rejected; check the App Key and App Secret", reply)
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
		require.Empty(t, fake.auth)
	}
	fake := newFake(t)
	fake.tokenReply = "HTTP 503 private-secret"
	err := send(fake.client())
	require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
	require.NotContains(t, err.Error(), "private")
}

func TestMissingCredentials(t *testing.T) {
	for _, change := range []func(*HTTPClient){
		func(c *HTTPClient) { c.config.AppKey = " " },
		func(c *HTTPClient) { c.credentials.AppSecret = "" },
		func(c *HTTPClient) { c.config.ExtraConfigJSON = "{}" },
	} {
		fake := newFake(t)
		client := fake.client()
		change(client)
		err := send(client)
		require.ErrorContains(t, err, "configuration_error: ")
		require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
		require.Empty(t, fake.tokenCalls)
	}
}

func TestQueuedCallCanBeCanceled(t *testing.T) {
	fake := newFake(t)
	started, release := make(chan struct{}), make(chan struct{})
	fake.handlers["X/Get"] = func(map[string]any) string { close(started); <-release; return ok }
	client := fake.client()
	first := make(chan error, 1)
	go func() { first <- send(client) }()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	begin := time.Now()
	err := client.call(ctx, "X/Get", "beisen test", nil, &anyReply{})
	require.EqualError(t, err, "network_timeout: beisen test timed out")
	require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
	require.Less(t, time.Since(begin), time.Second)
	close(release)
	require.NoError(t, <-first)
}
