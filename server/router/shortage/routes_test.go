package shortage

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	service "github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm"
)

func TestRoutesMatchTheManifest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	new(RouterGroup).InitShortageRouter(engine.Group(""))
	var routes, manifest []string
	for _, route := range engine.Routes() {
		routes = append(routes, route.Method+" "+route.Path)
	}
	for _, api := range service.APIs {
		manifest = append(manifest, api.Method+" "+api.Path)
	}
	require.ElementsMatch(t, manifest, routes)
}

func TestFlowOverHTTP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &model.Ask{}))
	var log bytes.Buffer
	oldDB, oldLog, oldConfig := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG
	global.GVA_DB = db
	global.GVA_LOG = zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.AddSync(&log), zap.DebugLevel))
	global.GVA_CONFIG.Shortage = config.Shortage{BaseDate: "2027-01-04"}
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG = oldDB, oldLog, oldConfig })
	engine := gin.New()
	user := uint(7)
	new(RouterGroup).InitShortageRouter(engine.Group("", func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: user, NickName: "张三"}})
	}))
	server := httptest.NewServer(engine)
	defer server.Close()
	call := func(method, path, body string) (string, http.Header) {
		request, err := http.NewRequest(method, server.URL+"/shortage/"+path, strings.NewReader(body))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		defer response.Body.Close()
		require.Equal(t, http.StatusOK, response.StatusCode)
		raw, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return string(raw), response.Header
	}
	get := func(path string) string { text, _ := call("GET", path, ""); return text }

	var list struct{ Data service.List }
	require.NoError(t, json.Unmarshal([]byte(get("list?days=14&reason=purchase_late&pageSize=5")), &list))
	require.Equal(t, 9, list.Data.Summary.Orders)
	require.Equal(t, "purchase_late", string(list.Data.ByReason[2].Code))
	require.Contains(t, get("list?days=soon"), "参数格式错误")
	require.Contains(t, get("list?days=400"), "天数须在")
	require.Contains(t, get("detail?order=MO-DEMO-0009&list=PB-DEMO-0009&line=6"), `"allocations":[`)
	require.Contains(t, get("supply?material="+url.QueryEscape("蓝牙主板")), "PO-DEMO-0012")
	require.Contains(t, get("changes?number=ECN-DEMO-0003"), `"inForce"`)
	require.Contains(t, get("material?material=WL-014"), "RC-DEMO-0144")
	refreshed, _ := call("POST", "refresh", "")
	require.Contains(t, refreshed, `"code":0`)

	stream, header := call("POST", "ask", `{"question":"未来两周哪些生产订单会缺料？"}`)
	require.Contains(t, header.Get("Content-Type"), "text/event-stream")
	require.Equal(t, "no", header.Get("X-Accel-Buffering"))
	var names []string
	var reply struct {
		Conversation string
		Text         string
		Lines        []model.Line
	}
	for _, block := range strings.Split(strings.TrimSpace(stream), "\n\n") {
		name, data, found := strings.Cut(block, "\n")
		require.True(t, found, block)
		names = append(names, strings.TrimPrefix(name, "event: "))
		require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(data, "data: ")), &reply))
	}
	require.Equal(t, []string{"call", "answer"}, names)
	require.Contains(t, reply.Text, "共 21 条缺料")
	require.Len(t, reply.Lines, 21)

	refused, header := call("POST", "ask", `{"question":""}`)
	require.Contains(t, header.Get("Content-Type"), "application/json")
	require.Contains(t, refused, "请写下问题")
	require.Contains(t, get("asks?conversation="+reply.Conversation), "未来两周哪些生产订单会缺料？")
	user = 8
	require.NotContains(t, get("asks?conversation="+reply.Conversation), "未来两周")

	// Questions and answers are kept in their own table only.
	var records []system.SysOperationRecord
	require.NoError(t, db.Find(&records).Error)
	raw, err := json.Marshal(records)
	require.NoError(t, err)
	for _, private := range []string{"未来两周", "MO-DEMO"} {
		require.NotContains(t, string(raw)+log.String(), private)
	}
}
