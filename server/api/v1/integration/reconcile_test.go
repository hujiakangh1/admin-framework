package integration_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReconcileApi(t *testing.T) {
	_, db := syncRouter(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubFlow{}, &integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}))
	router := gin.New()
	(&integrationRouter.ReconcileRouter{}).InitReconcileRouter(router.Group(""))
	call := func(method, path, body string) string {
		req := httptest.NewRequest(method, "/integration/reconcile"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Body.String()
	}
	overview := call(http.MethodGet, "/overview", "")
	require.Contains(t, overview, `"enabled":false,"runAt":"06:30"`)
	require.Contains(t, overview, `"running":false`)
	require.Contains(t, overview, `{"name":"lingxing_orders","title":"领星订单 ↔ 金蝶销售订单","active":false,"status":""`)

	require.Contains(t, call(http.MethodPut, "/setting", `{"runAt":"07:00"}`), "参数格式错误")
	require.Contains(t, call(http.MethodPut, "/setting", `{"enabled":true,"runAt":"7点"}`), "06:30 的形式")
	require.Contains(t, call(http.MethodPut, "/setting", `{"enabled":true,"runAt":"07:00"}`), "保存成功")
	require.Contains(t, call(http.MethodPost, "/run", ""), "1 分钟内开始")
	require.Contains(t, call(http.MethodGet, "/overview", ""), `"running":true`)

	require.Contains(t, call(http.MethodGet, "/itemList?page=1&pageSize=10", ""), `"list":[],"total":0`)
	require.NoError(t, db.Create(&integrationModel.HubReconcileItem{KeyHash: "h", CheckName: "lingxing_orders", BizKey: "O1", Kind: "target_missing", Status: integrationModel.ReconcileItemOpen, FirstSeenAt: time.Now(), LastSeenAt: time.Now()}).Error)
	require.Contains(t, call(http.MethodPost, "/item/action", `{"action":"ignore","ids":[1]}`), "请填写忽略原因")
	require.Contains(t, call(http.MethodPost, "/item/action", `{"action":"ignore","ids":[1],"reason":"已核对"}`), `"data":1`)
	require.Contains(t, call(http.MethodGet, "/itemList?status=ignored&check=lingxing_orders", ""), `"reason":"已核对"`)
}
