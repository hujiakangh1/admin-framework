package integration

import (
	"context"
	"slices"
	"strings"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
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
	require.NoError(t, db.AutoMigrate(&system.SysApi{}, &system.SysBaseMenu{}, &system.SysAuthority{}, &gormadapter.CasbinRule{}))
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func TestIntegrationProvisionerApplyIsIdempotentAndKeepsUnrelatedAccess(t *testing.T) {
	db := newProvisionDB(t)
	authority := system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}
	unrelated := system.SysBaseMenu{Name: "existingMenu", Path: "existing", Component: "view/existing.vue"}
	require.NoError(t, db.Create(&authority).Error)
	require.NoError(t, db.Create(&unrelated).Error)
	require.NoError(t, db.Model(&authority).Association("SysBaseMenus").Append(&unrelated))
	require.NoError(t, db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: "888", V1: "/customer/customer", V2: "GET"}).Error)

	provisioner := NewProvisioner(db, 888)
	reloads := 0
	provisioner.SetPolicyReloader(func() error { reloads++; return nil })
	require.NoError(t, provisioner.Apply(context.Background()))
	require.NoError(t, provisioner.Apply(context.Background()))
	require.Equal(t, 1, reloads)

	var apiCount, ruleCount, menuCount int64
	require.NoError(t, db.Model(&system.SysApi{}).Count(&apiCount).Error)
	require.EqualValues(t, len(IntegrationAPIs), apiCount)
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Count(&ruleCount).Error)
	require.EqualValues(t, len(IntegrationAPIs)+1, ruleCount)
	require.NoError(t, db.Model(&system.SysBaseMenu{}).Count(&menuCount).Error)
	require.EqualValues(t, len(IntegrationMenus)+1, menuCount)

	var parent, child system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "integration").First(&parent).Error)
	require.NoError(t, db.Where("name = ?", "integrationSync").First(&child).Error)
	require.Equal(t, parent.ID, child.ParentId)

	var loaded system.SysAuthority
	require.NoError(t, db.Preload("SysBaseMenus").Where("authority_id = ?", 888).First(&loaded).Error)
	require.Len(t, loaded.SysBaseMenus, len(IntegrationMenus)+1)
}

func TestIntegrationProvisionerRequiresAuthority(t *testing.T) {
	require.Error(t, NewProvisioner(newProvisionDB(t), 0).Apply(context.Background()))
	require.Error(t, NewProvisioner(newProvisionDB(t), 777).Apply(context.Background()))
}

func TestIntegrationAPIsIncludeSchedule(t *testing.T) {
	want := map[string]string{
		integrationRoute + "/sync/scheduleList": "GET",
		integrationRoute + "/sync/schedule":     "PUT",
	}
	for _, api := range IntegrationAPIs {
		if method, ok := want[api.Path]; ok && method == api.Method {
			delete(want, api.Path)
		}
	}
	require.Empty(t, want)
}

// A deployment from before the hub gets its access and menu, and other roles
// keep what they had.
func TestUpgradeAddsHubAccess(t *testing.T) {
	const hubPrefix = "/integration/hub/"
	db := newProvisionDB(t)
	require.NoError(t, db.Create(&system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}).Error)
	require.NoError(t, db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: "100", V1: integrationRoute + "/configList", V2: "GET"}).Error)
	allAPIs, allMenus := IntegrationAPIs, IntegrationMenus
	t.Cleanup(func() { IntegrationAPIs, IntegrationMenus = allAPIs, allMenus })
	IntegrationAPIs = slices.DeleteFunc(slices.Clone(allAPIs), func(api system.SysApi) bool { return strings.HasPrefix(api.Path, hubPrefix) })
	IntegrationMenus = slices.DeleteFunc(slices.Clone(allMenus), func(menu system.SysBaseMenu) bool { return menu.Name == "integrationHub" })
	provisioner := NewProvisioner(db, 888)
	provisioner.SetPolicyReloader(func() error { return nil })
	require.NoError(t, provisioner.Apply(context.Background()))
	IntegrationAPIs, IntegrationMenus = allAPIs, allMenus
	provisioner = NewProvisioner(db, 888) // the upgraded server starts again
	provisioner.SetPolicyReloader(func() error { return nil })
	require.NoError(t, provisioner.Apply(context.Background()))

	var apis, rules, others int64
	require.NoError(t, db.Model(&system.SysApi{}).Where("path LIKE ?", hubPrefix+"%").Count(&apis).Error)
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Where("v0 = ? AND v1 LIKE ?", "888", hubPrefix+"%").Count(&rules).Error)
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Where("v0 = ?", "100").Count(&others).Error)
	require.Equal(t, []int64{7, 7, 1}, []int64{apis, rules, others})
	var parent, menu system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "integration").First(&parent).Error)
	require.NoError(t, db.Where("name = ?", "integrationHub").First(&menu).Error)
	require.Equal(t, []any{parent.ID, "hub", "view/integration/hub/index.vue", "流程任务"}, []any{menu.ParentId, menu.Path, menu.Component, menu.Title})
	var granted int64
	require.NoError(t, db.Table("sys_authority_menus").Where("sys_authority_authority_id = 888 AND sys_base_menu_id = ?", menu.ID).Count(&granted).Error)
	require.EqualValues(t, 1, granted)
}

// A deployment from before the approval forms gets their access and menu, and
// other roles keep what they had: a trial shows what people filled in.
func TestUpgradeAddsApprovalAccess(t *testing.T) {
	const prefix = "/integration/approval/"
	db := newProvisionDB(t)
	require.NoError(t, db.Create(&system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}).Error)
	require.NoError(t, db.Create(&gormadapter.CasbinRule{Ptype: "p", V0: "100", V1: integrationRoute + "/configList", V2: "GET"}).Error)
	allAPIs, allMenus := IntegrationAPIs, IntegrationMenus
	t.Cleanup(func() { IntegrationAPIs, IntegrationMenus = allAPIs, allMenus })
	IntegrationAPIs = slices.DeleteFunc(slices.Clone(allAPIs), func(api system.SysApi) bool { return strings.HasPrefix(api.Path, prefix) })
	IntegrationMenus = slices.DeleteFunc(slices.Clone(allMenus), func(menu system.SysBaseMenu) bool { return menu.Name == "integrationApprovals" })
	provisioner := NewProvisioner(db, 888)
	provisioner.SetPolicyReloader(func() error { return nil })
	require.NoError(t, provisioner.Apply(context.Background()))
	IntegrationAPIs, IntegrationMenus = allAPIs, allMenus
	provisioner = NewProvisioner(db, 888) // the upgraded server starts again
	provisioner.SetPolicyReloader(func() error { return nil })
	require.NoError(t, provisioner.Apply(context.Background()))

	var apis, rules, others int64
	require.NoError(t, db.Model(&system.SysApi{}).Where("path LIKE ?", prefix+"%").Count(&apis).Error)
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Where("v0 = ? AND v1 LIKE ?", "888", prefix+"%").Count(&rules).Error)
	require.NoError(t, db.Model(&gormadapter.CasbinRule{}).Where("v0 = ?", "100").Count(&others).Error)
	require.Equal(t, []int64{6, 6, 1}, []int64{apis, rules, others})
	var parent, menu system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "integration").First(&parent).Error)
	require.NoError(t, db.Where("name = ?", "integrationApprovals").First(&menu).Error)
	require.Equal(t, []any{parent.ID, "approvals", "view/integration/approvals/index.vue", "审批表单"}, []any{menu.ParentId, menu.Path, menu.Component, menu.Title})
	var granted int64
	require.NoError(t, db.Table("sys_authority_menus").Where("sys_authority_authority_id = 888 AND sys_base_menu_id = ?", menu.ID).Count(&granted).Error)
	require.EqualValues(t, 1, granted)
}
