package blog_test

import (
	"bytes"
	"encoding/json"
	"github.com/flipped-aurora/gin-vue-admin/server/docs"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	router "github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func setup(t *testing.T, auth bool) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB = db
	global.GVA_LOG = zap.NewNop()
	t.Cleanup(func() { global.GVA_DB = oldDB; global.GVA_LOG = oldLog; _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.Article{}, &model.CaseStudy{}, &model.SiteProfile{}, &model.SlugReservation{}, &system.SysOperationRecord{}))
	engine := gin.New()
	private := engine.Group("")
	if auth {
		private.Use(middleware.JWTAuth())
	}
	new(router.RouterGroup).InitBlogRouter(private, engine.Group(""))
	return engine, db
}
func call(t *testing.T, engine *gin.Engine, method, path, body string) map[string]json.RawMessage {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, r)
	var result map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result), w.Body.String())
	return result
}
func TestPublicBlogSurfaceAndUniformMissing(t *testing.T) {
	engine, db := setup(t, false)
	s := svc.NewArticleService(db)
	a, err := s.Save(req.SaveArticleReq{Slug: "draft-article", Title: "草稿", Summary: "private", ContentMarkdown: "private-markdown"})
	require.NoError(t, err)
	for _, slug := range []string{a.Slug, "missing"} {
		got := call(t, engine, "GET", "/public/articles/"+slug, "")
		require.JSONEq(t, `7`, string(got["code"]))
		require.JSONEq(t, `{}`, string(got["data"]))
		require.JSONEq(t, `"内容不存在"`, string(got["msg"]))
	}
	require.NoError(t, s.Publish(a.ID, nil))
	got := call(t, engine, "GET", "/public/articles/"+a.Slug, "")
	require.JSONEq(t, `0`, string(got["code"]))
	var detail map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(got["data"], &detail))
	for _, key := range []string{"id", "status", "createdAt", "updatedAt"} {
		require.NotContains(t, detail, key)
	}
	require.NoError(t, s.Offline(a.ID))
	got = call(t, engine, "GET", "/public/articles/"+a.Slug, "")
	require.JSONEq(t, `7`, string(got["code"]))
	public := map[string]bool{}
	for _, route := range engine.Routes() {
		if len(route.Path) > 8 && route.Path[:8] == "/public/" {
			require.Equal(t, "GET", route.Method)
			public[route.Path] = true
		}
	}
	require.Len(t, public, 5)
	for _, path := range []string{"/public/articles", "/public/articles/:slug", "/public/cases", "/public/cases/:slug", "/public/site-profile"} {
		require.True(t, public[path], path)
	}
}
func TestBlogContentWriteAuditAndBodyCannotSelectRecord(t *testing.T) {
	engine, db := setup(t, false)
	got := call(t, engine, "POST", "/blog/articles", `{"id":999,"title":"草稿","slug":"private-content","summary":"摘要","contentMarkdown":"secret-markdown","status":"published"}`)
	require.JSONEq(t, `0`, string(got["code"]))
	var a model.Article
	require.NoError(t, db.First(&a).Error)
	require.NotEqualValues(t, 999, a.ID)
	require.Equal(t, "draft", a.Status)
	got = call(t, engine, "PUT", "/blog/site-profile", `{"contactChannels":[{"kind":"email","label":"内部","value":"private@example.test","isPublic":false}]}`)
	require.JSONEq(t, `0`, string(got["code"]))
	rows := []system.SysOperationRecord{}
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Equal(t, "[敏感内容不记录]", row.Body)
		require.Equal(t, "[敏感内容不记录]", row.Resp)
	}
	got = call(t, engine, "PUT", "/blog/articles/0", `{}`)
	require.JSONEq(t, `7`, string(got["code"]))
}
func TestBlogContentWriteRequiresAuthentication(t *testing.T) {
	engine, db := setup(t, true)
	call(t, engine, http.MethodPost, "/blog/articles", `{"slug":"no-auth"}`)
	var count int64
	require.NoError(t, db.Model(&model.Article{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestBlogSwaggerMatchesRoutesAndGeneratedFormats(t *testing.T) {
	engine, _ := setup(t, false)
	type document struct {
		Paths       map[string]interface{} `json:"paths" yaml:"paths"`
		Definitions map[string]interface{} `json:"definitions" yaml:"definitions"`
	}
	var jsonDoc, yamlDoc, goDoc document
	jsonBytes, err := os.ReadFile("../../docs/swagger.json")
	require.NoError(t, err)
	yamlBytes, err := os.ReadFile("../../docs/swagger.yaml")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(jsonBytes, &jsonDoc))
	require.NoError(t, yaml.Unmarshal(yamlBytes, &yamlDoc))
	require.NoError(t, json.Unmarshal([]byte(docs.SwaggerInfo.ReadDoc()), &goDoc))
	require.Equal(t, jsonDoc.Paths, yamlDoc.Paths)
	require.Equal(t, jsonDoc.Definitions, yamlDoc.Definitions)
	require.Equal(t, jsonDoc.Paths, goDoc.Paths)
	require.Equal(t, jsonDoc.Definitions, goDoc.Definitions)
	param := regexp.MustCompile(`:([a-zA-Z]+)`)
	for _, route := range engine.Routes() {
		path := param.ReplaceAllString(route.Path, `{$1}`)
		pathItem, ok := jsonDoc.Paths[path].(map[string]interface{})
		require.True(t, ok, path)
		operation, ok := pathItem[strings.ToLower(route.Method)].(map[string]interface{})
		require.True(t, ok, route.Method+" "+path)
		if strings.HasPrefix(path, "/blog/") {
			require.NotEmpty(t, operation["security"])
		} else {
			require.Empty(t, operation["security"])
		}
	}
}
