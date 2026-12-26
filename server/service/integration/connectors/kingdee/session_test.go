package kingdee

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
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

func TestRejectionClasses(t *testing.T) {
	want := map[int][2]transport.Class{ // read, write
		13: {transport.ClassTransient, transport.ClassTransient},
		14: {transport.ClassTransient, transport.ClassTransient},
		4:  {transport.ClassTransient, transport.ClassUnknown},
		6:  {transport.ClassTransient, transport.ClassUnknown},
		15: {transport.ClassConnection, transport.ClassConnection},
	}
	for _, code := range []int{0, 2, 3, 5, 7, 8, 9, 10, 11, 12, 99} {
		want[code] = [2]transport.Class{transport.ClassRejected, transport.ClassRejected}
	}
	for code, classes := range want {
		for i, write := range []bool{false, true} {
			status, ok := statusOf([]byte(fmt.Sprintf(`{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":%d,"Errors":[{"Message":"no"}]}}}`, code)))
			require.True(t, ok)
			err := rejection(status, "kingdee test", write)
			require.EqualError(t, err, "remote_error: kingdee test failed: no")
			require.Equal(t, classes[i], transport.ClassOf(err), "code %d write %t", code, write)
			require.Equal(t, code, transport.CodeOf(err))
		}
	}
}

func TestStatusAcceptsStringValues(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		if sessionCookie(r) == "s1" {
			return `{"Result":{"ResponseStatus":{"IsSuccess":"false","MsgCode":"1"}}}`
		}
		return `{"Result":{"ResponseStatus":{"IsSuccess":"true","MsgCode":""},"Id":"7","Number":"N7"}}`
	}
	got, err := f.client(salesOptions).CreateSalesOrder(context.Background(), samplePayload())
	require.NoError(t, err)
	require.Equal(t, SalesOrderResult{BillID: "7", BillNo: "N7"}, got)
	require.Equal(t, int32(2), f.logins.Load())
}

func TestLoginFailuresAreConnectionErrors(t *testing.T) {
	call := func(c *HTTPClient) error {
		_, err := c.invoke(context.Background(), "Save", "kingdee test", map[string]any{})
		return err
	}
	for name, body := range map[string]string{"rejected": `{"LoginResultType":0}`, "html": `<html>`} {
		f := newFakeKingdee(t)
		f.loginBody = body
		require.Equal(t, transport.ClassConnection, transport.ClassOf(call(f.client(""))), name)
	}
	f := newFakeKingdee(t)
	noAccount := NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: f.server.URL, AppKey: "app-1"}, f.server.Client(), transport.Credentials{Username: "user", AppSecret: "secret-value"})
	require.Equal(t, transport.ClassConnection, transport.ClassOf(call(noAccount)))
}

func TestSessionLostTwiceIsConnectionError(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		return `{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":1}}}`
	}
	_, err := f.client("").invoke(context.Background(), "Save", "kingdee test", map[string]any{})
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	require.Equal(t, int32(2), f.count("Save").Load())
}

func TestUnreadableWriteReplyIsUnknown(t *testing.T) {
	f := newFakeKingdee(t)
	html := func(r *http.Request, body map[string]any) string { return `<html>maintenance</html>` }
	f.handlers["Save"], f.handlers["ExecuteBillQuery"] = html, html
	_, err := f.client(salesOptions).CreateSalesOrder(context.Background(), samplePayload())
	require.Equal(t, transport.ClassUnknown, transport.ClassOf(err))
	_, err = f.client(salesOptions).FindSalesOrderByExternalNo(context.Background(), "111")
	require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
}

func TestClientSerializesCalls(t *testing.T) {
	f := newFakeKingdee(t)
	f.count("ExecuteBillQuery")
	var active, peak atomic.Int32
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		if n := active.Add(1); n > peak.Load() {
			peak.Store(n)
		}
		time.Sleep(5 * time.Millisecond)
		active.Add(-1)
		return `[]`
	}
	c := f.client("")
	errs := make([]error, 10)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = c.invoke(context.Background(), "ExecuteBillQuery", "kingdee test", map[string]any{})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), peak.Load())
	require.Equal(t, int32(1), f.logins.Load())
	require.Equal(t, int32(10), f.count("ExecuteBillQuery").Load())
}

func TestLoginCountIncludesReLogins(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		if sessionCookie(r) == "s1" {
			return `[[{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":1}}}]]`
		}
		return `[]`
	}
	c := f.client("")
	require.Zero(t, c.LoginCount())
	require.NoError(t, c.TestConnection(context.Background()))
	require.Equal(t, 1, c.LoginCount())
	_, err := c.invoke(context.Background(), queryService, "kingdee test", map[string]any{})
	require.NoError(t, err)
	require.Equal(t, 2, c.LoginCount())
}

// A caller waiting for its turn has sent nothing, so even a write is safe to
// try again.
func TestWaitingCallStopsWhenCanceled(t *testing.T) {
	for name, tc := range map[string]struct {
		context func() (context.Context, context.CancelFunc)
		text    string
	}{
		"canceled": {func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(50*time.Millisecond, cancel)
			return ctx, cancel
		}, "request_canceled: kingdee test canceled"},
		"timed out": {func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 50*time.Millisecond)
		}, "network_timeout: kingdee test timed out"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeKingdee(t)
			started, release := make(chan struct{}), make(chan struct{})
			f.count("ExecuteBillQuery")
			f.count("Save")
			f.handlers["ExecuteBillQuery"] = func(*http.Request, map[string]any) string {
				close(started)
				<-release
				return `[]`
			}
			f.handlers["Save"] = saved(savedReply)
			c := f.client("")
			first := make(chan error, 1)
			go func() {
				_, err := c.invoke(context.Background(), queryService, "kingdee test", map[string]any{})
				first <- err
			}()
			<-started

			ctx, cancel := tc.context()
			defer cancel()
			second := make(chan error, 1)
			go func() {
				_, err := c.invoke(ctx, "Save", "kingdee test", map[string]any{})
				second <- err
			}()
			var err error
			select {
			case err = <-second:
			case <-time.After(time.Second):
				t.Error("the waiting call did not stop")
			}
			require.Equal(t, 1, c.LoginCount())
			close(release)
			require.NoError(t, <-first)
			require.EqualError(t, err, tc.text)
			require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
			require.Zero(t, f.count("Save").Load())
		})
	}
}

func TestBeisenIDFieldIsRequired(t *testing.T) {
	f := newFakeKingdee(t)
	field, err := f.client(`{"beisenIdField":"F_ABC_BeisenId"}`).BeisenIDField()
	require.NoError(t, err)
	require.Equal(t, "F_ABC_BeisenId", field)
	_, err = f.client("").BeisenIDField()
	require.EqualError(t, err, "configuration_error: 金蝶连接没有填写“北森 ID 字段”")
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	_, err = f.client(`{"beisenIdField":"x"}`).BeisenIDField()
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
}

func TestApprovalNoFieldIsRequired(t *testing.T) {
	f := newFakeKingdee(t)
	field, err := f.client(`{"approvalNoField":"F_ABC_FeishuNo"}`).ApprovalNoField()
	require.NoError(t, err)
	require.Equal(t, "F_ABC_FeishuNo", field)
	_, err = f.client(`{"beisenIdField":"F_ABC"}`).ApprovalNoField()
	require.EqualError(t, err, "configuration_error: 金蝶连接没有填写“飞书审批编号字段”")
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	_, err = f.client(`{"approvalNoField":"x"}`).ApprovalNoField()
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
}
