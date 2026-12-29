package blog_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const visitBrowser = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func visitRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	engine, db := publicBlogRouter(t)
	require.NoError(t, db.AutoMigrate(&blogModel.VisitorLink{}, &blogModel.Visit{}, &blogModel.VisitPage{}, &system.SysOperationRecord{}))
	return engine, db
}

// sendVisit reports a page from address, like the public site does. Each test
// uses its own addresses: the limit per address is shared by the process.
func sendVisit(t *testing.T, engine *gin.Engine, address, agent, body string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/public/visits", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", agent)
	request.RemoteAddr = address + ":40000"
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)
	require.JSONEq(t, `{"code":0,"data":{},"msg":"操作成功"}`, writer.Body.String())
	require.Equal(t, "no-store", writer.Header().Get("Cache-Control"))
}

func visitBody(visitor int, path, ref string) string {
	return fmt.Sprintf(`{"visitorId":"3f2b8c1e-5a4d-4e6f-8a7b-%012d","path":%q,"referrer":"www.baidu.com","ref":%q}`, visitor, path, ref)
}

func countVisits(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&blogModel.Visit{}).Count(&count).Error)
	return count
}

func TestRecordVisitAlwaysSucceedsForVisitors(t *testing.T) {
	engine, db := visitRouter(t)
	const address = "203.0.113.10"
	for _, body := range []string{"", "{", `[]`, `{"visitorId":1}`, visitBody(1, "/admin", "")} {
		sendVisit(t, engine, address, visitBrowser, body)
	}
	sendVisit(t, engine, address, "Mozilla/5.0 (compatible; Baiduspider/2.0)", visitBody(1, "/", ""))
	oversized := strings.TrimSuffix(visitBody(1, "/", ""), "}") + `,"padding":"` + strings.Repeat("x", 4096) + `"}`
	sendVisit(t, engine, address, visitBrowser, oversized)
	require.Zero(t, countVisits(t, db))

	sendVisit(t, engine, address, visitBrowser, visitBody(1, "/", ""))
	require.EqualValues(t, 1, countVisits(t, db))
	var visit blogModel.Visit
	require.NoError(t, db.First(&visit).Error)
	require.Equal(t, address, visit.IP)
	require.Equal(t, "www.baidu.com", visit.ReferrerHost)

	require.NoError(t, db.Migrator().DropTable(&blogModel.Visit{}))
	sendVisit(t, engine, address, visitBrowser, visitBody(2, "/", ""))
}

func TestRecordVisitLimitsEachAddress(t *testing.T) {
	engine, db := visitRouter(t)
	for i := range 65 {
		sendVisit(t, engine, "203.0.113.20", visitBrowser, visitBody(i, "/", ""))
	}
	require.EqualValues(t, 60, countVisits(t, db))
	sendVisit(t, engine, "203.0.113.21", visitBrowser, visitBody(100, "/", ""))
	require.EqualValues(t, 61, countVisits(t, db))
}

func TestVisitAdminEndpoints(t *testing.T) {
	engine, db := visitRouter(t)
	decode := func(response map[string]json.RawMessage, target any) {
		t.Helper()
		require.JSONEq(t, "0", string(response["code"]), string(response["msg"]))
		require.NoError(t, json.Unmarshal(response["data"], target))
	}

	var link blogRes.VisitorLink
	decode(requestJSON(t, engine, http.MethodPost, "/blog/visitor-links", []byte(`{"name":"甲公司-简历"}`)), &link)
	require.Len(t, link.Code, 8)
	sendVisit(t, engine, "203.0.113.30", visitBrowser, visitBody(1, "/", link.Code))
	sendVisit(t, engine, "203.0.113.30", visitBrowser, visitBody(1, "/about", ""))
	sendVisit(t, engine, "203.0.113.31", visitBrowser, visitBody(2, "/", ""))

	var page struct {
		List                  []blogRes.Visit
		Total, Page, PageSize int
	}
	decode(requestJSON(t, engine, http.MethodGet, "/blog/visits?page=1&pageSize=10", nil), &page)
	require.Equal(t, 2, page.Total)
	decode(requestJSON(t, engine, http.MethodGet, fmt.Sprintf("/blog/visits?linkId=%d", link.ID), nil), &page)
	require.Equal(t, 1, page.Total)
	require.Equal(t, "甲公司-简历", page.List[0].LinkName)
	require.Len(t, page.List[0].Pages, 2)
	invalid := requestJSON(t, engine, http.MethodGet, "/blog/visits?linkId=abc", nil)
	require.JSONEq(t, `"请求参数无效"`, string(invalid["msg"]))

	var summary blogRes.VisitSummary
	decode(requestJSON(t, engine, http.MethodGet, "/blog/visits/summary", nil), &summary)
	require.Equal(t, blogRes.VisitCount{Visitors: 2, Views: 3}, summary.Today)

	decode(requestJSON(t, engine, http.MethodPut, fmt.Sprintf("/blog/visitor-links/%d", link.ID), []byte(`{"id":999,"name":"乙公司-简历"}`)), &link)
	require.Equal(t, "乙公司-简历", link.Name)
	var links struct{ List []blogRes.VisitorLink }
	decode(requestJSON(t, engine, http.MethodGet, "/blog/visitor-links", nil), &links)
	require.Len(t, links.List, 1)
	require.Equal(t, "乙公司-简历", links.List[0].Name)
	require.EqualValues(t, 1, links.List[0].Visits)
	require.WithinDuration(t, time.Now(), *links.List[0].LastVisitAt, time.Minute)

	empty := requestJSON(t, engine, http.MethodPost, "/blog/visitor-links", []byte(`{"name":" "}`))
	require.JSONEq(t, `"请填写名字，例如“XX公司-简历”"`, string(empty["msg"]))
	withID := requestJSON(t, engine, http.MethodPost, "/blog/visitor-links", []byte(`{"id":1,"name":"x"}`))
	require.JSONEq(t, `"创建请求不能包含 ID"`, string(withID["msg"]))
	missing := requestJSON(t, engine, http.MethodPut, "/blog/visitor-links/999", []byte(`{"name":"x"}`))
	require.JSONEq(t, `"内容不存在"`, string(missing["msg"]))
	broken := requestJSON(t, engine, http.MethodPut, "/blog/visitor-links/abc", []byte(`{"name":"x"}`))
	require.JSONEq(t, `"请求参数无效"`, string(broken["msg"]))

	require.JSONEq(t, "0", string(requestJSON(t, engine, http.MethodDelete, fmt.Sprintf("/blog/visitor-links/%d", link.ID), nil)["code"]))
	response := requestJSON(t, engine, http.MethodGet, "/blog/visitor-links", nil)
	require.True(t, bytes.Contains(response["data"], []byte(`"list":[]`)), string(response["data"]))

	// Company names stay out of the audit log.
	var audits []system.SysOperationRecord
	require.NoError(t, db.Find(&audits).Error)
	require.NotEmpty(t, audits)
	for _, audit := range audits {
		require.NotContains(t, audit.Body+audit.Resp, "公司")
	}
}
