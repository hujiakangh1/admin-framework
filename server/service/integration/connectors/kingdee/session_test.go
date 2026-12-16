package kingdee

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInvokeLogsInOnceAndSendsCookie(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "s1", sessionCookie(r))
		return `[]`
	}
	c := f.client("")
	_, err := c.invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{"data": map[string]any{}})
	require.NoError(t, err)
	_, err = c.invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{"data": map[string]any{}})
	require.NoError(t, err)
	require.Equal(t, int32(1), f.logins.Load())
}

func TestInvokeUsesBodySessionIDWhenNoCookie(t *testing.T) {
	f := newFakeKingdee(t)
	f.loginBody = `{"LoginResultType":1,"KDSVCSessionId":"s9"}`
	// Replace the login handler with one that sets no cookie.
	f.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "AuthService") {
			f.logins.Add(1)
			w.Write([]byte(f.loginBody))
			return
		}
		require.Equal(t, "s9", sessionCookie(r))
		w.Write([]byte(`[]`))
	})
	_, err := f.client("").invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{"data": map[string]any{}})
	require.NoError(t, err)
}

func TestInvokeReloginsOnceOnSessionLost(t *testing.T) {
	f := newFakeKingdee(t)
	lost := `[[{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":1,"Errors":[{"Message":"会话信息已丢失"}]}}}]]`
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		if sessionCookie(r) == "s1" {
			return lost
		}
		return `[]`
	}
	_, err := f.client("").invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{"data": map[string]any{}})
	require.NoError(t, err)
	require.Equal(t, int32(2), f.logins.Load())
	require.Equal(t, int32(2), f.count("ExecuteBillQuery").Load())
}

func TestInvokeStopsAfterOneRelogin(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		return `{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":1}}}`
	}
	_, err := f.client("").invoke(context.Background(), "Save", "kingdee test", map[string]any{})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "auth_failed:"), err.Error())
	require.Equal(t, int32(2), f.logins.Load())
	require.Equal(t, int32(2), f.count("Save").Load())
}

func TestInvokeReportsLoginFailureWithoutSecrets(t *testing.T) {
	f := newFakeKingdee(t)
	f.loginBody = `{"LoginResultType":0,"Message":"secret-value"}`
	_, err := f.client("").invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "auth_failed:"), err.Error())
	require.NotContains(t, err.Error(), "secret-value")
}
