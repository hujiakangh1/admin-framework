package blog_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
	"gorm.io/gorm/logger"
)

func newAuditBlogTestEngine(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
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
		&system.SysOperationRecord{},
	))

	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
		_ = sqlDB.Close()
	})

	engine := gin.New()
	private, public := engine.Group(""), engine.Group("")
	(&blogRouter.RouterGroup{}).InitBlogRouter(private, public)
	return engine, db
}

func TestBlogContentWriteAuditDoesNotPersistMarkdownOrContacts(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	articleBody := []byte(`{"title":"internal-case","slug":"internal-case","summary":"summary","contentMarkdown":"secret-markdown"}`)
	writeBlogRequest(t, engine, http.MethodPost, "/blog/articles", articleBody)
	profileBody := []byte(`{"contactChannels":[{"kind":"email","label":"private","value":"private@example.test","isPublic":false}]}`)
	writeBlogRequest(t, engine, http.MethodPut, "/blog/site-profile", profileBody)

	var records []system.SysOperationRecord
	require.NoError(t, db.Order("id ASC").Find(&records).Error)
	require.Len(t, records, 2)
	for _, record := range records {
		require.Equal(t, "[敏感内容不记录]", record.Body)
		require.Equal(t, "[敏感内容不记录]", record.Resp)
		serialized, err := json.Marshal(record)
		require.NoError(t, err)
		for _, sensitive := range []string{"secret-markdown", "private@example.test", "internal-case"} {
			require.NotContains(t, string(serialized), sensitive)
		}
	}
}

func TestPrivateBlogReadDoesNotRecordAudit(t *testing.T) {
	engine, db := newAuditBlogTestEngine(t)
	request := httptest.NewRequest(http.MethodGet, "/blog/articles", nil)
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)

	var auditCount int64
	require.NoError(t, db.Model(&system.SysOperationRecord{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func TestPrivateBlogWriteRejectsUnauthenticatedRequestBeforeCreation(t *testing.T) {
	_, db := newAuditBlogTestEngine(t)
	protected := gin.New()
	private, public := protected.Group(""), protected.Group("")
	private.Use(middleware.JWTAuth())
	(&blogRouter.RouterGroup{}).InitBlogRouter(private, public)

	request := httptest.NewRequest(http.MethodPost, "/blog/articles", bytes.NewReader([]byte(`{"title":"private","slug":"private","summary":"summary","contentMarkdown":"body"}`)))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	protected.ServeHTTP(writer, request)
	require.Equal(t, http.StatusUnauthorized, writer.Code)

	var count int64
	require.NoError(t, db.Model(&blogModel.Article{}).Count(&count).Error)
	require.Zero(t, count)
	var auditCount int64
	require.NoError(t, db.Model(&system.SysOperationRecord{}).Count(&auditCount).Error)
	require.Zero(t, auditCount)
}

func writeBlogRequest(t *testing.T, engine *gin.Engine, method, path string, body []byte) {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, http.StatusOK, writer.Code)
}
