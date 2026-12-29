package blog_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogRouter "github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func publicBlogRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&blogModel.Article{},
		&blogModel.CaseStudy{},
		&blogModel.SiteProfile{},
		&blogModel.SlugReservation{},
		&blogModel.GitHubProject{},
	))

	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB = db
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB = previousDB
		global.GVA_LOG = previousLog
		_ = sqlDB.Close()
	})

	engine := gin.New()
	private, public := engine.Group(""), engine.Group("")
	(&blogRouter.RouterGroup{}).InitBlogRouter(private, public)
	return engine, db
}

func requestJSON(t *testing.T, engine *gin.Engine, method, path string, body []byte) map[string]json.RawMessage {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)

	var response map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(writer.Body.Bytes(), &response))
	return response
}

func TestPublicArticleEndpointsOnlyExposePublishedContent(t *testing.T) {
	engine, db := publicBlogRouter(t)
	draft := blogModel.Article{Title: "draft", Slug: "private-draft", Summary: "hidden", ContentMarkdown: "# hidden", Status: blogModel.PublicationStatusDraft}
	publishedAt := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	published := blogModel.Article{Title: "live", Slug: "live-article", Summary: "visible", ContentMarkdown: "# live", Status: blogModel.PublicationStatusPublished, PublishedAt: &publishedAt}
	require.NoError(t, db.Create(&draft).Error)
	require.NoError(t, db.Create(&published).Error)

	list := requestJSON(t, engine, http.MethodGet, "/public/articles?page=1&pageSize=10", nil)
	require.JSONEq(t, "0", string(list["code"]))
	require.Contains(t, string(list["data"]), "live-article")
	require.NotContains(t, string(list["data"]), "private-draft")

	for _, slug := range []string{"private-draft", "missing", "live-article"} {
		detail := requestJSON(t, engine, http.MethodGet, "/public/articles/"+slug, nil)
		if slug == "live-article" {
			require.JSONEq(t, "0", string(detail["code"]))
		} else {
			require.JSONEq(t, "7", string(detail["code"]))
			require.JSONEq(t, `"内容不存在"`, string(detail["msg"]))
			require.NotContains(t, string(detail["data"]), "draft")
		}
	}
}

func TestPublicCaseDetailHasNoAdminFields(t *testing.T) {
	engine, db := publicBlogRouter(t)
	publishedAt := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	caseStudy := blogModel.CaseStudy{
		Title: "case", Slug: "public-case", Scenario: "scenario", ResultSummary: "result",
		PainPoints: "pain", Solution: "solution", ResultMetrics: "metrics", TechnologyStackJSON: `["Go"]`,
		MyRole: "接口联调",
		Status: blogModel.PublicationStatusPublished, PublishedAt: &publishedAt,
	}
	require.NoError(t, db.Create(&caseStudy).Error)

	response := requestJSON(t, engine, http.MethodGet, "/public/cases/public-case", nil)
	require.JSONEq(t, "0", string(response["code"]))
	var data map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response["data"], &data))
	require.JSONEq(t, `"接口联调"`, string(data["myRole"]))
	for _, field := range []string{"id", "status", "createdAt", "updatedAt"} {
		_, found := data[field]
		require.False(t, found, "public case response must not expose %s", field)
	}
}

func TestPublicBlogRouteSurfaceContainsOnlyReadsAndVisitReports(t *testing.T) {
	engine, _ := publicBlogRouter(t)
	actual := make(map[string]struct{})
	for _, route := range engine.Routes() {
		if len(route.Path) >= len("/public/") && route.Path[:len("/public/")] == "/public/" {
			if route.Path != "/public/visits" {
				require.Equal(t, http.MethodGet, route.Method, "public write route registered: %s %s", route.Method, route.Path)
			}
			actual[route.Method+" "+route.Path] = struct{}{}
		}
	}
	expected := map[string]struct{}{
		"GET /public/articles":             {},
		"GET /public/articles/:slug":       {},
		"GET /public/cases":                {},
		"GET /public/cases/:slug":          {},
		"GET /public/site-profile":         {},
		"GET /public/projects":             {},
		"GET /public/pages/articles/:slug": {},
		"GET /public/pages/cases/:slug":    {},
		"GET /public/sitemap.xml":          {},
		// Visit reports are the only thing an anonymous visitor may write.
		"POST /public/visits": {},
	}
	require.Equal(t, expected, actual)
}

func TestPublicSiteProfileDoesNotInitializeSingleton(t *testing.T) {
	engine, db := publicBlogRouter(t)

	response := requestJSON(t, engine, http.MethodGet, "/public/site-profile", nil)
	require.JSONEq(t, `{"code":7,"data":{},"msg":"内容不存在"}`, string(mustMarshalResponse(t, response)))

	var count int64
	require.NoError(t, db.Model(&blogModel.SiteProfile{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestPublicArticleAndCaseDetailsHideNonPublicContentWithUniformEnvelope(t *testing.T) {
	engine, db := publicBlogRouter(t)
	publishedAt := time.Date(2026, 10, 21, 9, 0, 0, 0, time.UTC)
	articles := []blogModel.Article{
		{Title: "draft", Slug: "article-draft", Summary: "hidden", ContentMarkdown: "hidden", Status: blogModel.PublicationStatusDraft},
		{Title: "offline", Slug: "article-offline", Summary: "hidden", ContentMarkdown: "hidden", Status: blogModel.PublicationStatusDraft, PublishedAt: &publishedAt},
		{Title: "deleted", Slug: "article-deleted", Summary: "hidden", ContentMarkdown: "hidden", Status: blogModel.PublicationStatusPublished, PublishedAt: &publishedAt},
	}
	for index := range articles {
		require.NoError(t, db.Create(&articles[index]).Error)
	}
	require.NoError(t, db.Delete(&articles[2]).Error)
	cases := []blogModel.CaseStudy{
		{Title: "draft", Slug: "case-draft", Scenario: "s", ResultSummary: "r", PainPoints: "p", Solution: "s", ResultMetrics: "m", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusDraft},
		{Title: "offline", Slug: "case-offline", Scenario: "s", ResultSummary: "r", PainPoints: "p", Solution: "s", ResultMetrics: "m", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusDraft, PublishedAt: &publishedAt},
		{Title: "deleted", Slug: "case-deleted", Scenario: "s", ResultSummary: "r", PainPoints: "p", Solution: "s", ResultMetrics: "m", TechnologyStackJSON: `[]`, Status: blogModel.PublicationStatusPublished, PublishedAt: &publishedAt},
	}
	for index := range cases {
		require.NoError(t, db.Create(&cases[index]).Error)
	}
	require.NoError(t, db.Delete(&cases[2]).Error)

	for _, path := range []string{
		"/public/articles/article-draft", "/public/articles/article-offline", "/public/articles/article-deleted", "/public/articles/article-missing",
		"/public/cases/case-draft", "/public/cases/case-offline", "/public/cases/case-deleted", "/public/cases/case-missing",
	} {
		response := requestJSON(t, engine, http.MethodGet, path, nil)
		require.JSONEq(t, `{"code":7,"data":{},"msg":"内容不存在"}`, string(mustMarshalResponse(t, response)), path)
	}
}

func TestPublicListRejectsInvalidPaginationAndFeaturedWithoutDataChanges(t *testing.T) {
	engine, db := publicBlogRouter(t)
	for _, path := range []string{
		"/public/articles?page=abc",
		"/public/articles?pageSize=abc",
		"/public/articles?featured=invalid",
		"/public/cases?page=abc",
		"/public/cases?pageSize=abc",
		"/public/cases?featured=invalid",
	} {
		response := requestJSON(t, engine, http.MethodGet, path, nil)
		require.JSONEq(t, "7", string(response["code"]), path)
		require.JSONEq(t, `"内容暂不可用"`, string(response["msg"]), path)
	}
	var articles, cases int64
	require.NoError(t, db.Model(&blogModel.Article{}).Count(&articles).Error)
	require.NoError(t, db.Model(&blogModel.CaseStudy{}).Count(&cases).Error)
	require.Zero(t, articles)
	require.Zero(t, cases)
}

func mustMarshalResponse(t *testing.T, response map[string]json.RawMessage) []byte {
	t.Helper()
	encoded, err := json.Marshal(response)
	require.NoError(t, err)
	return encoded
}

var _ = commonRes.Response{}
