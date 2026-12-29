package system

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newMenuPruneDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(
		&system.SysBaseMenu{}, &system.SysBaseMenuParameter{}, &system.SysBaseMenuBtn{},
		&system.SysAuthority{}, &system.SysAuthorityBtn{},
	))
	return db
}

func createMenu(t *testing.T, db *gorm.DB, name string, parent uint) system.SysBaseMenu {
	t.Helper()
	menu := system.SysBaseMenu{Name: name, Path: name, ParentId: parent, Component: "view/" + name + ".vue", Meta: system.Meta{Title: name}}
	require.NoError(t, db.Create(&menu).Error)
	return menu
}

func menuNames(t *testing.T, db *gorm.DB) map[string]uint {
	t.Helper()
	var menus []system.SysBaseMenu
	require.NoError(t, db.Find(&menus).Error)
	names := make(map[string]uint, len(menus))
	for _, menu := range menus {
		names[menu.Name] = menu.ParentId
	}
	return names
}

func TestPruneRetiredMenusRemovesSubtreesAndKeepsMediaAndAnnouncements(t *testing.T) {
	db := newMenuPruneDB(t)
	dashboard := createMenu(t, db, "dashboard", 0)
	superAdmin := createMenu(t, db, "superAdmin", 0)
	createMenu(t, db, "authority", superAdmin.ID)
	example := createMenu(t, db, "example", 0)
	upload := createMenu(t, db, "upload", example.ID)
	customer := createMenu(t, db, "customer", example.ID)
	tools := createMenu(t, db, "systemTools", 0)
	autoCode := createMenu(t, db, "autoCode", tools.ID)
	createMenu(t, db, "deepChild", autoCode.ID)
	plugin := createMenu(t, db, "plugin", 0)
	anInfo := createMenu(t, db, "anInfo", plugin.ID)
	createMenu(t, db, "installPlugin", plugin.ID)
	state := createMenu(t, db, "state", 0)

	admin := system.SysAuthority{AuthorityId: 888, AuthorityName: "admin", DefaultRouter: "dashboard"}
	viewer := system.SysAuthority{AuthorityId: 8881, AuthorityName: "viewer", DefaultRouter: "state"}
	require.NoError(t, db.Create(&admin).Error)
	require.NoError(t, db.Create(&viewer).Error)
	require.NoError(t, db.Model(&admin).Association("SysBaseMenus").Append([]system.SysBaseMenu{dashboard, upload, customer, autoCode, anInfo}))
	require.NoError(t, db.Model(&viewer).Association("SysBaseMenus").Append([]system.SysBaseMenu{dashboard, state}))
	btn := system.SysBaseMenuBtn{Name: "add", SysBaseMenuID: customer.ID}
	require.NoError(t, db.Create(&btn).Error)
	require.NoError(t, db.Create(&system.SysAuthorityBtn{AuthorityId: 888, SysMenuID: customer.ID, SysBaseMenuBtnID: btn.ID}).Error)
	require.NoError(t, db.Create(&system.SysBaseMenuParameter{SysBaseMenuID: autoCode.ID, Type: "query", Key: "k", Value: "v"}).Error)

	preview, err := PlanRetiredMenuPrune(db)
	require.NoError(t, err)
	require.Len(t, preview.Delete, 8)
	require.Len(t, menuNames(t, db), 13, "preview must not write")

	plan, err := PruneRetiredMenus(db)
	require.NoError(t, err)
	require.Len(t, plan.Delete, 8)
	require.Len(t, plan.Move, 2)
	require.Equal(t, "upload", plan.Move[0].Name)
	require.Equal(t, "anInfo", plan.Move[1].Name)
	require.Equal(t, []uint{8881}, plan.ResetAuthorities)

	require.Equal(t, map[string]uint{
		"dashboard": 0, "superAdmin": 0, "authority": superAdmin.ID, "upload": superAdmin.ID,
		"anInfo": superAdmin.ID,
	}, menuNames(t, db))

	var moved system.SysBaseMenu
	require.NoError(t, db.First(&moved, upload.ID).Error)
	require.Equal(t, 13, moved.Sort)
	moved = system.SysBaseMenu{}
	require.NoError(t, db.First(&moved, anInfo.ID).Error)
	require.Equal(t, 14, moved.Sort)

	var adminMenus []system.SysBaseMenu
	require.NoError(t, db.Model(&admin).Association("SysBaseMenus").Find(&adminMenus))
	require.Len(t, adminMenus, 3, "only dashboard, upload and anInfo links remain")
	var count int64
	require.NoError(t, db.Model(&system.SysBaseMenuBtn{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.Model(&system.SysBaseMenuParameter{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, db.First(&viewer, "authority_id = ?", 8881).Error)
	require.Equal(t, "dashboard", viewer.DefaultRouter)

	again, err := PruneRetiredMenus(db)
	require.NoError(t, err)
	require.Empty(t, again.Delete)
	require.Empty(t, again.Move)
}

func TestPruneRetiredMenusDeletesKeptMenusWithoutSuperAdmin(t *testing.T) {
	db := newMenuPruneDB(t)
	example := createMenu(t, db, "example", 0)
	createMenu(t, db, "upload", example.ID)
	plugin := createMenu(t, db, "plugin", 0)
	createMenu(t, db, "anInfo", plugin.ID)

	plan, err := PruneRetiredMenus(db)
	require.NoError(t, err)
	require.Empty(t, plan.Move)
	require.Len(t, plan.Delete, 4)
	require.Empty(t, menuNames(t, db))
}
