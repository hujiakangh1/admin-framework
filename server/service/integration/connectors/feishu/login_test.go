package feishu

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

func loginClient(t *testing.T, tokenReply, userReply string) *HTTPClient {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := userReply
		switch r.URL.Path {
		case "/oauth/v3/token":
			require.NoError(t, r.ParseForm())
			require.Equal(t, url.Values{"grant_type": {"authorization_code"}, "client_id": {"cli_test_app"}, "client_secret": {"private-secret"}, "code": {"c1"}, "redirect_uri": {"https://a.example.com/timesheet"}}, r.PostForm)
			reply = tokenReply
		case "/open-apis/authen/v1/user_info":
			require.Equal(t, "Bearer private-user-token", r.Header.Get("Authorization"))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if reply[0] != '{' {
			w.WriteHeader(http.StatusBadRequest)
			reply = reply[1:]
		}
		fmt.Fprint(w, reply)
	}))
	t.Cleanup(server.Close)
	return NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: server.URL, AppKey: "cli_test_app"}, server.Client(), transport.Credentials{AppSecret: "private-secret"})
}

func TestLoginOpenID(t *testing.T) {
	const token = `{"code":0,"access_token":"private-user-token","expires_in":7200}`
	exchange := func(tokenReply, userReply string) (string, error) {
		return loginClient(t, tokenReply, userReply).LoginOpenID(context.Background(), "c1", "https://a.example.com/timesheet")
	}
	openID, err := exchange(token, `{"code":0,"data":{"open_id":"ou_1","name":"private-name"}}`)
	require.NoError(t, err)
	require.Equal(t, "ou_1", openID)

	_, err = exchange(`!{"code":20065,"error":"invalid_grant","error_description":"private-secret"}`, "")
	require.True(t, IsWrongLoginCode(err))
	require.NotContains(t, err.Error(), "private")
	_, err = exchange(`!{"code":20010}`, "")
	require.True(t, IsRefusedUser(err))
	require.False(t, IsWrongLoginCode(err))
	for _, replies := range [][2]string{{`{"code":0}`, ""}, {`{}`, ""}, {token, `{"code":0,"data":{}}`}, {token, `{"code":20005,"msg":"invalid"}`}} {
		_, err = exchange(replies[0], replies[1])
		require.Error(t, err)
		require.False(t, IsWrongLoginCode(err))
		require.NotContains(t, err.Error(), "private")
	}
}

func TestLoginURL(t *testing.T) {
	client := NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: "https://open.feishu.cn", AppKey: "cli_test_app"}, nil, transport.Credentials{AppSecret: "private-secret"})
	require.Equal(t, "https://accounts.feishu.cn/open-apis/authen/v1/authorize?client_id=cli_test_app&redirect_uri=https%3A%2F%2Fa.example.com%2Ftimesheet&response_type=code&state=s1", client.LoginURL("https://a.example.com/timesheet", "s1"))
}
