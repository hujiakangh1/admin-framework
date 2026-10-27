package blog_test

import (
	"context"
	adapter "github.com/casbin/gorm-adapter/v3"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestProvisionerIdempotentPreservesOtherAccess(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&system.SysApi{}, &system.SysAuthority{}, &system.SysBaseMenu{}, &adapter.CasbinRule{}))
	authority := system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}
	require.NoError(t, db.Create(&authority).Error)
	unrelated := system.SysBaseMenu{Name: "existingMenu", Path: "existing", Component: "view/existing.vue"}
	require.NoError(t, db.Create(&unrelated).Error)
	require.NoError(t, db.Model(&authority).Association("SysBaseMenus").Append(&unrelated))
	policy := adapter.CasbinRule{Ptype: "p", V0: "888", V1: "/customer/customer", V2: "GET"}
	require.NoError(t, db.Create(&policy).Error)
	p := svc.NewProvisioner(db, 888)
	p.ReloadCasbin = func() error { return nil }
	require.NoError(t, p.Apply(context.Background()))
	require.NoError(t, p.Apply(context.Background()))
	var menus []system.SysBaseMenu
	require.NoError(t, db.Model(&authority).Association("SysBaseMenus").Find(&menus))
	require.Len(t, menus, 5)
	var count int64
	require.NoError(t, db.Model(&adapter.CasbinRule{}).Where("v0 = ?", "888").Count(&count).Error)
	require.EqualValues(t, 17, count)
	require.NoError(t, db.Model(&model.SiteProfile{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.Error(t, svc.NewProvisioner(db, 0).Apply(context.Background()))
}
