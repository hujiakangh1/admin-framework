package blog_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestBlogRouterRegistersOnlyPublicReadContracts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&blogModel.Article{}, &blogModel.CaseStudy{}, &blogModel.SiteProfile{}, &blogModel.SlugReservation{}, &blogModel.GitHubProject{}))
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
		_ = sqlDB.Close()
	})

	engine := gin.New()
	private, public := engine.Group(""), engine.Group("")
	(&blog.RouterGroup{}).InitBlogRouter(private, public)

	expectedPublic := map[string]bool{
		"GET /public/site-profile":         false,
		"GET /public/articles":             false,
		"GET /public/articles/:slug":       false,
		"GET /public/cases":                false,
		"GET /public/cases/:slug":          false,
		"GET /public/projects":             false,
		"GET /public/pages/articles/:slug": false,
		"GET /public/pages/cases/:slug":    false,
		"GET /public/sitemap.xml":          false,
	}
	for _, route := range engine.Routes() {
		if strings.HasPrefix(route.Path, "/public/") {
			require.Equal(t, http.MethodGet, route.Method, "public write route %s %s", route.Method, route.Path)
			matched := expectedPublic[route.Method+" "+route.Path]
			require.Contains(t, expectedPublic, route.Method+" "+route.Path, "unexpected public route")
			require.False(t, matched, "duplicate public route %s %s", route.Method, route.Path)
			expectedPublic[route.Method+" "+route.Path] = true
		}
	}
	for route, registered := range expectedPublic {
		require.True(t, registered, "missing public route %s", route)
	}
}

func TestBlogRouterRegistersGitHubProjectAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	private, public := engine.Group(""), engine.Group("")
	(&blog.RouterGroup{}).InitBlogRouter(private, public)
	registered := map[string]bool{}
	for _, route := range engine.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, route := range []string{
		"GET /blog/projects", "POST /blog/projects", "GET /blog/projects/:id", "PUT /blog/projects/:id",
		"DELETE /blog/projects/:id", "POST /blog/projects/:id/sync", "POST /blog/projects/sync",
	} {
		require.True(t, registered[route], route)
	}
}
