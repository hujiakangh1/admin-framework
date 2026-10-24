package blog_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogRouter "github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newPublicBlogTestEngine(t *testing.T) (*gorm.DB, *gin.Engine) {
	t.Helper()
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&blogModel.Article{}, &blogModel.CaseStudy{},
		&blogModel.SiteProfile{}, &blogModel.SlugReservation{},
	))
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
		_ = sqlDB.Close()
	})

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	privateGroup := engine.Group("private-test")
	publicGroup := engine.Group("")
	(&blogRouter.RouterGroup{}).InitBlogRouter(privateGroup, publicGroup)
	return db, engine
}

func publicBlogRequest(t *testing.T, engine *gin.Engine, path string) map[string]json.RawMessage {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)
	var body map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(writer.Body.Bytes(), &body))
	return body
}

func TestPublicArticleVisibility(t *testing.T) {
	db, engine := newPublicBlogTestEngine(t)
	draft := blogModel.Article{
		Title: "Draft", Slug: "draft", Summary: "draft",
		ContentMarkdown: "draft", Status: blogModel.PublicationStatusDraft,
	}
	require.NoError(t, db.Create(&draft).Error)

	listBody := publicBlogRequest(t, engine, "/public/articles?page=1&pageSize=10")
	var listEnvelope struct {
		Code int `json:"code"`
		Data struct {
			List []struct {
				Slug string `json:"slug"`
			} `json:"list"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(mustJSON(t, listBody), &listEnvelope))
	require.Equal(t, 0, listEnvelope.Code)
	require.Empty(t, listEnvelope.Data.List)
	missingBody := publicBlogRequest(t, engine, "/public/articles/draft")
	require.JSONEq(t, `{"code":7,"data":{},"msg":"内容不存在"}`, string(mustJSON(t, missingBody)))

	now := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	published := blogModel.Article{
		Title: "Published", Slug: "published", Summary: "public",
		ContentMarkdown: "body", Status: blogModel.PublicationStatusPublished,
		PublishedAt: &now,
	}
	require.NoError(t, db.Create(&published).Error)
	listBody = publicBlogRequest(t, engine, "/public/articles?page=1&pageSize=10")
	require.NoError(t, json.Unmarshal(mustJSON(t, listBody), &listEnvelope))
	require.Equal(t, 0, listEnvelope.Code)
	require.Len(t, listEnvelope.Data.List, 1)
	require.Equal(t, "published", listEnvelope.Data.List[0].Slug)

	publishedBody := publicBlogRequest(t, engine, "/public/articles/published")
	var detailEnvelope struct {
		Code int `json:"code"`
		Data struct {
			Slug string `json:"slug"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(mustJSON(t, publishedBody), &detailEnvelope))
	require.Equal(t, 0, detailEnvelope.Code)
	require.Equal(t, "published", detailEnvelope.Data.Slug)
}

func TestPublicSiteProfileMissingUsesNotFoundEnvelope(t *testing.T) {
	_, engine := newPublicBlogTestEngine(t)

	body := publicBlogRequest(t, engine, "/public/site-profile")
	require.JSONEq(t, `{"code":7,"data":{},"msg":"内容不存在"}`, string(mustJSON(t, body)))
}

func TestPublicCaseDetailDoesNotExposeAdminFields(t *testing.T) {
	db, engine := newPublicBlogTestEngine(t)
	now := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	caseStudy := blogModel.CaseStudy{
		Title: "Case", Slug: "case", Scenario: "ERP", ResultSummary: "Result",
		PainPoints: "Pain", Solution: "Solution", ResultMetrics: "Metrics",
		TechnologyStackJSON: `["Go"]`, Status: blogModel.PublicationStatusPublished,
		PublishedAt: &now,
	}
	require.NoError(t, db.Create(&caseStudy).Error)
	body := publicBlogRequest(t, engine, "/public/cases/case")
	var envelope struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(mustJSON(t, body), &envelope))
	for _, field := range []string{"id", "status", "createdAt", "updatedAt"} {
		_, found := envelope.Data[field]
		require.False(t, found, "public case detail must not expose %s", field)
	}
}

func mustJSON(t *testing.T, body map[string]json.RawMessage) []byte {
	t.Helper()
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	return encoded
}
