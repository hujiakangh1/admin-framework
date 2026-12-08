package blog_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap/zaptest/observer"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	blogRouter "github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func newAuditBlogTestEngine(t *testing.T) (*gin.Engine, *gorm.DB) {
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
		&system.SysOperationRecord{},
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

func TestBlogContentWriteAuditDoesNotPersistMarkdownOrContacts(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	article := []byte(`{"title":"internal-case","slug":"internal-case","summary":"summary","contentMarkdown":"secret-markdown"}`)
	requestJSON(t, engine, http.MethodPost, "/blog/articles", article)
	profile := []byte(`{"heroSummary":"internal-case","contactChannels":[{"kind":"email","label":"private","value":"private@example.test","isPublic":false}]}`)
	requestJSON(t, engine, http.MethodPut, "/blog/site-profile", profile)

	for _, path := range []string{"/blog/articles", "/blog/site-profile"} {
		var record system.SysOperationRecord
		require.NoError(t, db.Where("path = ?", path).Last(&record).Error)
		serialized, err := json.Marshal(record)
		require.NoError(t, err)
		for _, sensitive := range []string{"secret-markdown", "private@example.test", "internal-case"} {
			require.NotContains(t, string(serialized), sensitive)
		}
		require.Equal(t, "[敏感内容不记录]", record.Body)
		require.Equal(t, "[敏感内容不记录]", record.Resp)
	}
}

func TestPrivateBlogWriteRejectsUnauthenticatedRequestBeforeCreation(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	protected := gin.New()
	private, public := protected.Group(""), protected.Group("")
	private.Use(middleware.JWTAuth())
	(&blogRouter.RouterGroup{}).InitBlogRouter(private, public)

	request := []byte(`{"title":"private","slug":"private","summary":"summary","contentMarkdown":"body"}`)
	httpRequest := httptest.NewRequest(http.MethodPost, "/blog/articles", bytes.NewReader(request))
	httpRequest.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	protected.ServeHTTP(writer, httpRequest)
	require.Equal(t, http.StatusUnauthorized, writer.Code)

	var count int64
	require.NoError(t, db.Model(&blogModel.Article{}).Count(&count).Error)
	require.Zero(t, count)
	_ = engine
}

func TestPrivateBlogValidationAndDatabaseErrorsUseStableMessages(t *testing.T) {
	engine, _ := newAuditBlogTestEngine(t)
	for _, test := range []struct {
		name      string
		method    string
		path      string
		body      []byte
		message   string
		forbidden []string
	}{
		{
			name: "article nonnumeric ID", method: http.MethodGet, path: "/blog/articles/not-a-number",
			message: "请求参数无效", forbidden: []string{"invalid syntax", "ParseUint"},
		},
		{
			name: "article update nonnumeric ID", method: http.MethodPut, path: "/blog/articles/not-a-number", body: []byte(`{}`),
			message: "请求参数无效", forbidden: []string{"invalid syntax", "ParseUint"},
		},
		{
			name: "article publish nonnumeric ID", method: http.MethodPost, path: "/blog/articles/not-a-number/publish", body: []byte(`{}`),
			message: "请求参数无效", forbidden: []string{"invalid syntax", "ParseUint"},
		},
		{
			name: "case update nonnumeric ID", method: http.MethodPut, path: "/blog/cases/not-a-number", body: []byte(`{}`),
			message: "请求参数无效", forbidden: []string{"invalid syntax", "ParseUint"},
		},
		{
			name: "case publish nonnumeric ID", method: http.MethodPost, path: "/blog/cases/not-a-number/publish", body: []byte(`{}`),
			message: "请求参数无效", forbidden: []string{"invalid syntax", "ParseUint"},
		},
		{
			name: "article missing record", method: http.MethodGet, path: "/blog/articles/999",
			message: "内容不存在", forbidden: []string{"record not found", "SELECT"},
		},
		{
			name: "case missing record", method: http.MethodGet, path: "/blog/cases/999",
			message: "内容不存在", forbidden: []string{"record not found", "SELECT"},
		},
		{
			name: "profile malformed JSON", method: http.MethodPut, path: "/blog/site-profile", body: []byte(`{"contactChannels":`),
			message: "请求参数无效", forbidden: []string{"unexpected EOF", "invalid character"},
		},
		{
			name: "article malformed JSON", method: http.MethodPost, path: "/blog/articles", body: []byte(`{"title":`),
			message: "请求参数无效", forbidden: []string{"unexpected EOF", "invalid character"},
		},
		{
			name: "case malformed JSON", method: http.MethodPost, path: "/blog/cases", body: []byte(`{"title":`),
			message: "请求参数无效", forbidden: []string{"unexpected EOF", "invalid character"},
		},
		{
			name: "article publish malformed JSON", method: http.MethodPost, path: "/blog/articles/1/publish", body: []byte(`{"publishedAt":`),
			message: "请求参数无效", forbidden: []string{"unexpected EOF", "invalid character"},
		},
		{
			name: "case publish malformed JSON", method: http.MethodPost, path: "/blog/cases/1/publish", body: []byte(`{"publishedAt":`),
			message: "请求参数无效", forbidden: []string{"unexpected EOF", "invalid character"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := requestJSON(t, engine, test.method, test.path, test.body)
			require.JSONEq(t, "7", string(response["code"]))
			require.JSONEq(t, `"`+test.message+`"`, string(response["msg"]))
			for _, unwanted := range test.forbidden {
				require.NotContains(t, string(response["msg"]), unwanted)
			}
		})
	}
}

func TestPrivateBlogDatabaseFailuresAreLoggedAndDoNotLeak(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	observedCore, logs := observer.New(zap.ErrorLevel)
	previousLog := global.GVA_LOG
	global.GVA_LOG = zap.New(observedCore)
	t.Cleanup(func() { global.GVA_LOG = previousLog })

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, path := range []string{"/blog/articles/1", "/blog/cases/1", "/blog/site-profile"} {
		response := requestJSON(t, engine, http.MethodGet, path, nil)
		require.JSONEq(t, "7", string(response["code"]), path)
		require.JSONEq(t, `"操作失败"`, string(response["msg"]), path)
		for _, rawDatabaseText := range []string{"database is closed", "sql: database"} {
			require.NotContains(t, string(response["msg"]), rawDatabaseText, path)
		}
	}
	entries := logs.FilterMessage("Blog 私有接口处理失败").All()
	require.Len(t, entries, 3, "each unexpected private database error must be logged by the Blog boundary")
}

func TestPrivateBlogBusinessValidationErrorRemainsStable(t *testing.T) {
	engine, _ := newAuditBlogTestEngine(t)
	response := requestJSON(t, engine, http.MethodPost, "/blog/articles", []byte(`{"title":"article","slug":"Invalid Slug","summary":"summary","contentMarkdown":"body"}`))
	require.JSONEq(t, "7", string(response["code"]))
	require.JSONEq(t, `"slug 必须为 2-120 位小写 kebab-case"`, string(response["msg"]))
}

func TestPrivateBlogInvalidWritesDoNotCreateContent(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	for _, test := range []struct {
		method string
		path   string
		body   []byte
	}{
		{method: http.MethodPost, path: "/blog/articles", body: []byte(`{"title":`)},
		{method: http.MethodPost, path: "/blog/cases", body: []byte(`{"title":`)},
		{method: http.MethodPut, path: "/blog/articles/not-a-number", body: []byte(`{}`)},
		{method: http.MethodPut, path: "/blog/cases/not-a-number", body: []byte(`{}`)},
	} {
		response := requestJSON(t, engine, test.method, test.path, test.body)
		require.JSONEq(t, "7", string(response["code"]))
	}
	var articles, cases int64
	require.NoError(t, db.Model(&blogModel.Article{}).Count(&articles).Error)
	require.NoError(t, db.Model(&blogModel.CaseStudy{}).Count(&cases).Error)
	require.Zero(t, articles)
	require.Zero(t, cases)
}

func TestPrivateBlogMissingColumnReportsOutdatedSchema(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	observedCore, logs := observer.New(zap.ErrorLevel)
	previousLog := global.GVA_LOG
	global.GVA_LOG = zap.New(observedCore)
	t.Cleanup(func() { global.GVA_LOG = previousLog })

	// A release added certifications_json, but production skipped the migration.
	require.NoError(t, db.Exec("ALTER TABLE blog_site_profiles DROP COLUMN certifications_json").Error)

	response := requestJSON(t, engine, http.MethodPut, "/blog/site-profile", []byte(`{"brandName":"brand","capabilities":[],"contactChannels":[]}`))
	require.JSONEq(t, "7", string(response["code"]))
	require.JSONEq(t, `"博客数据表结构未升级，请联系管理员执行数据库迁移"`, string(response["msg"]))
	require.NotContains(t, string(response["msg"]), "certifications_json")

	entries := logs.FilterMessage("博客数据表结构未升级，缺少以下表或字段").All()
	require.Len(t, entries, 1)
	require.Contains(t, entries[0].ContextMap()["missing"], "blog_site_profiles.certifications_json")
}
