package standardcost

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	service "github.com/flipped-aurora/gin-vue-admin/server/service/standardcost"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestRoutesMatchTheManifest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	new(RouterGroup).InitStandardCostRouter(engine.Group(""))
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
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &model.Setting{}, &model.Month{}, &model.Product{}, &model.Material{}, &model.Note{}))
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	engine := gin.New()
	new(RouterGroup).InitStandardCostRouter(engine.Group("", func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 7, NickName: "张三"}})
	}))
	send := func(method, path, contentType string, body *bytes.Buffer) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "/cost/"+path, body)
		request.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, request)
		require.Equal(t, http.StatusOK, w.Code)
		return w
	}
	call := func(method, path, body string) string {
		return send(method, path, "application/json", bytes.NewBufferString(body)).Body.String()
	}
	upload := func(month string, content []byte) string {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		require.NoError(t, form.WriteField("month", month))
		part, err := form.CreateFormFile("file", "a.xlsx")
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
		require.NoError(t, form.Close())
		return send("POST", "import", form.FormDataContentType(), &body).Body.String()
	}

	now := time.Now().In(time.FixedZone("CST", 8*3600))
	month := now.AddDate(0, 0, -now.Day()).Format("2006-01")
	template := send("GET", "template?month="+month, "", new(bytes.Buffer))
	require.Contains(t, template.Header().Get("Content-Disposition"), "filename*=UTF-8''%E6%A0%87")
	file, err := excelize.OpenReader(template.Body)
	require.NoError(t, err)
	defer file.Close()
	require.NoError(t, file.SetSheetRow("产品", "A2", &[]any{"P1", "产品一", 1000, 0, 0, 0, 0, 0, 0}))
	require.NoError(t, file.SetSheetRow("材料", "A2", &[]any{"P1", "M1", "钢板", "kg", 2, 10, 2250, 22500}))
	var filled bytes.Buffer
	require.NoError(t, file.Write(&filled))

	require.Contains(t, call("POST", "import", "{}"), "没有收到文件")
	require.Contains(t, upload(month, make([]byte, 12<<20)), "10 MB")
	require.Contains(t, upload("2020-01", filled.Bytes()), "不同")
	require.Contains(t, upload(month, filled.Bytes()), `"code":0`)
	var reply struct{ Data service.MonthView }
	require.NoError(t, json.Unmarshal([]byte(call("GET", "month?month="+month, "")), &reply))
	require.Equal(t, 1, reply.Data.Pending)
	require.Contains(t, call("GET", "product?id=1", ""), `"usage":2500`)
	require.Contains(t, call("GET", "product", ""), "参数格式错误")
	require.Contains(t, call("POST", "close", `{"month":"`+month+`"}`), "还有 1 条")
	require.Contains(t, call("POST", "note", `{"month":"`+month+`","productCode":"P1","item":"material_usage","amount":2500,"reason":"损耗"}`), `"code":0`)
	require.Contains(t, call("GET", "month?month="+month, ""), `"author":"张三"`)
	require.Contains(t, call("POST", "close", `{"month":"`+month+`"}`), `"code":0`)
	require.True(t, strings.HasPrefix(send("GET", "export?month="+month, "", new(bytes.Buffer)).Body.String(), "PK"))
	require.Contains(t, call("GET", "export?month=2020-01", ""), "还没有上传")
	require.Contains(t, call("POST", "reopen", `{"month":"`+month+`","reason":"补录"}`), `"code":0`)
	require.Contains(t, call("PUT", "limits", `{"percent":3,"minAmount":500}`), `"code":0`)
	require.Contains(t, call("GET", "limits", ""), `"minAmount":500`)
}
