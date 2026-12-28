package blog

import (
	"context"
	"errors"
	"fmt"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newProvisionDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&system.SysApi{}, &system.SysIgnoreApi{}, &system.SysBaseMenu{}, &system.SysAuthority{},
		&gormadapter.CasbinRule{},
	))
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func TestProvisionerApplyIsIdempotentAndKeepsUnrelatedAccess(t *testing.T) {
	db := newProvisionDB(t)
	authority := system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}
	unrelatedMenu := system.SysBaseMenu{Name: "existingMenu", Path: "existing", Component: "view/existing.vue"}
	require.NoError(t, db.Create(&authority).Error)
	require.NoError(t, db.Create(&unrelatedMenu).Error)
	require.NoError(t, db.Model(&authority).Association("SysBaseMenus").Append(&unrelatedMenu))
	require.NoError(t, db.Create(&system.SysApi{ApiGroup: "customer", Method: "GET", Path: "/customer/customer"}).Error)
	require.NoError(t, db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: "888", V1: "/customer/customer", V2: "GET"}).Error)

	provisioner := NewProvisioner(db, 888)
	require.NoError(t, provisioner.Migrate(context.Background()))
	reloads := 0
	provisioner.reloadCasbin = func() error {
		reloads++
		return nil
	}
	require.NoError(t, provisioner.Apply(context.Background()))
	require.NoError(t, provisioner.Apply(context.Background()))

	require.Equal(t, int64(1), countPolicy(t, db, "888", "/customer/customer", "GET"))
	require.Equal(t, int64(1), countPolicy(t, db, "888", "/blog/articles", "POST"))
	require.Equal(t, int64(1), countMenuByName(t, db, "brandSite"))
	require.Equal(t, int64(1), countMenuByName(t, db, "blogArticle"))
	require.True(t, authorityHasMenu(t, db, 888, "blogArticle"))
	require.True(t, authorityHasMenu(t, db, 888, "existingMenu"))
	require.Equal(t, 1, reloads)

	var profile blogModel.SiteProfile
	require.NoError(t, db.Where("id = ?", 1).First(&profile).Error)
	for _, public := range blogPublicGETPaths {
		require.Equal(t, int64(1), countIgnore(t, db, httpMethodGET, public))
		require.Zero(t, countAPI(t, db, httpMethodGET, public))
		require.Zero(t, countPolicy(t, db, "888", public, httpMethodGET))
	}
	require.Equal(t, int64(1), countIgnore(t, db, httpMethodPOST, "/public/visits"))
	require.Zero(t, countIgnore(t, db, httpMethodGET, "/public/visits"))
	require.Equal(t, int64(1), countPolicy(t, db, "888", "/blog/visits", httpMethodGET))
	require.Zero(t, countPolicy(t, db, "888", "/public/visits", httpMethodPOST))
	require.True(t, authorityHasMenu(t, db, 888, "blogVisit"))
}

func TestProvisionerApplyCorrectsKnownBlogMetadata(t *testing.T) {
	db := newProvisionDB(t)
	authority := system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}
	require.NoError(t, db.Create(&authority).Error)
	require.NoError(t, db.Create(&system.SysApi{ApiGroup: "stale", Method: "GET", Path: "/blog/articles", Description: "stale"}).Error)
	require.NoError(t, db.Create(&system.SysBaseMenu{Name: "brandSite", Path: "stale", Component: "stale"}).Error)

	provisioner := NewProvisioner(db, 888)
	require.NoError(t, provisioner.Migrate(context.Background()))
	provisioner.reloadCasbin = func() error { return nil }
	require.NoError(t, provisioner.Apply(context.Background()))

	var api system.SysApi
	require.NoError(t, db.Where("method = ? AND path = ?", "GET", "/blog/articles").First(&api).Error)
	require.Equal(t, "个人品牌站", api.ApiGroup)
	require.Equal(t, "获取文章管理列表", api.Description)
	var parent system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "brandSite").First(&parent).Error)
	require.Equal(t, "brand-site", parent.Path)
	require.Equal(t, "view/routerHolder.vue", parent.Component)
}

func TestProvisionerMigrateCreatesOnlyBlogTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	require.NoError(t, NewProvisioner(db, 888).Migrate(context.Background()))
	for _, model := range []interface{}{&blogModel.Article{}, &blogModel.CaseStudy{}, &blogModel.SiteProfile{}, &blogModel.SlugReservation{}, &blogModel.GitHubProject{}, &blogModel.VisitorLink{}, &blogModel.Visit{}, &blogModel.VisitPage{}} {
		require.True(t, db.Migrator().HasTable(model))
	}
	for _, model := range []interface{}{&system.SysApi{}, &system.SysIgnoreApi{}, &system.SysBaseMenu{}, &system.SysAuthority{}, &gormadapter.CasbinRule{}} {
		require.False(t, db.Migrator().HasTable(model))
	}
}

func TestProvisionerApplyRejectsZeroAuthority(t *testing.T) {
	err := NewProvisioner(newProvisionDB(t), 0).Apply(context.Background())
	require.EqualError(t, err, "blog provisioner requires a non-zero authority ID")
}

func TestProvisionerDoesNotReloadAfterFailedTransaction(t *testing.T) {
	db := newProvisionDB(t)
	provisioner := NewProvisioner(db, 888)
	reloads := 0
	provisioner.reloadCasbin = func() error { reloads++; return nil }

	require.EqualError(t, provisioner.Apply(context.Background()), "record not found")
	require.Zero(t, reloads)
}

func TestPublicGETPathsReturnsDefensiveCopy(t *testing.T) {
	want := []string{
		"/public/articles",
		"/public/articles/:slug",
		"/public/cases",
		"/public/cases/:slug",
		"/public/site-profile",
		"/public/projects",
		"/public/pages/articles/:slug",
		"/public/pages/cases/:slug",
		"/public/sitemap.xml",
	}

	paths := PublicGETPaths()
	require.Equal(t, want, paths)
	paths[0] = "/public/mutated"
	require.Equal(t, want, PublicGETPaths())
}

func TestProvisionerManifestContainsOnlyPrivateBlogMetadata(t *testing.T) {
	for _, api := range BlogAPIs {
		require.NotContains(t, api.Path, "/public/")
	}
	for _, policy := range BlogPolicies(888) {
		require.NotContains(t, policy.V1, "/public/")
	}
	require.Len(t, BlogAPIs, 29)
	require.Len(t, BlogPolicies(888), 29)
	require.Len(t, BlogMenus, 6)
	require.Equal(t, "blogProject", BlogMenus[4].Name)
	require.Equal(t, "view/blog/projects/index.vue", BlogMenus[4].Component)
	require.Equal(t, "blogVisit", BlogMenus[5].Name)
	require.Equal(t, "view/blog/visits/index.vue", BlogMenus[5].Component)
	require.Contains(t, PublicGETPaths(), "/public/projects")
}

func TestProvisionerApplyReportsAuthorityNotFound(t *testing.T) {
	err := NewProvisioner(newProvisionDB(t), 888).Apply(context.Background())
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound), fmt.Sprintf("expected not found, got %v", err))
}

func countPolicy(t *testing.T, db *gorm.DB, authority, path, method string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Where("ptype = ? AND v0 = ? AND v1 = ? AND v2 = ?", "p", authority, path, method).Count(&count).Error)
	return count
}

func countMenuByName(t *testing.T, db *gorm.DB, name string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&system.SysBaseMenu{}).Where("name = ?", name).Count(&count).Error)
	return count
}

func countAPI(t *testing.T, db *gorm.DB, method, path string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&system.SysApi{}).Where("method = ? AND path = ?", method, path).Count(&count).Error)
	return count
}

func countIgnore(t *testing.T, db *gorm.DB, method, path string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&system.SysIgnoreApi{}).Where("method = ? AND path = ?", method, path).Count(&count).Error)
	return count
}

func authorityHasMenu(t *testing.T, db *gorm.DB, authorityID uint, name string) bool {
	t.Helper()
	var count int64
	require.NoError(t, db.Table("sys_authority_menus").Joins("JOIN sys_base_menus ON sys_base_menus.id = sys_authority_menus.sys_base_menu_id").Where("sys_authority_menus.sys_authority_authority_id = ? AND sys_base_menus.name = ?", authorityID, name).Count(&count).Error)
	return count == 1
}
