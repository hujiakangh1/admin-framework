package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	integrationApi "github.com/flipped-aurora/gin-vue-admin/server/api/v1/integration"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAlertSettingKeepsSecretsPrivate(t *testing.T) {
	_, db := syncRouter(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAlertChannel{}, &integrationModel.HubAlertState{}, &integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}))
	reply := `{"code":0}`
	t.Cleanup(integrationApi.SetAlertClient(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(reply)), Request: r}, nil
	})}))
	router := gin.New()
	(&integrationRouter.AlertRouter{}).InitAlertRouter(router.Group(""))
	call := func(method, path, body string) string {
		req := httptest.NewRequest(method, "/integration/alert"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.NotContains(t, w.Body.String(), "marker")
		return w.Body.String()
	}
	const body = `{"enabled":true,"webhook":"https://open.feishu.cn/open-apis/bot/v2/hook/marker-token","secret":"marker-secret"}`

	require.Contains(t, call(http.MethodGet, "/setting", ""), `"hasWebhook":false`)
	require.Contains(t, call(http.MethodPost, "/test", body), "已发送")
	require.Contains(t, call(http.MethodGet, "/setting", ""), `"hasWebhook":false`)
	require.Contains(t, call(http.MethodPut, "/setting", `{"webhook":""}`), "参数格式错误")
	require.Contains(t, call(http.MethodPut, "/setting", `{"enabled":true}`), "请填写机器人地址")
	require.Contains(t, call(http.MethodPut, "/setting", body), "保存成功")
	require.Contains(t, call(http.MethodGet, "/setting", ""), `"enabled":true,"hasWebhook":true,"hasSecret":true`)
	reply = `{"code":19021}`
	require.Contains(t, call(http.MethodPost, "/test", `{"enabled":true}`), "签名校验没有通过")

	var records []system.SysOperationRecord
	require.NoError(t, db.Find(&records).Error)
	require.NotEmpty(t, records)
	for _, record := range records {
		require.NotContains(t, record.Body+record.Resp+record.ErrorMessage, "marker")
	}
}
