package utils

import (
	"path/filepath"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openCasbinTestDB(t *testing.T, name string, rules ...gormadapter.CasbinRule) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), name)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		if raw, err := db.DB(); err == nil {
			_ = raw.Close()
		}
	})
	require.NoError(t, db.AutoMigrate(&gormadapter.CasbinRule{}))
	for _, rule := range rules {
		require.NoError(t, db.Create(&rule).Error)
	}
	return db
}

func resetCasbinForTest(t *testing.T) {
	t.Helper()
	prevDB := global.GVA_DB
	casbinMu.Lock()
	casbinEnforcer, casbinDB = nil, nil
	casbinMu.Unlock()
	t.Cleanup(func() {
		global.GVA_DB = prevDB
		casbinMu.Lock()
		casbinEnforcer, casbinDB = nil, nil
		casbinMu.Unlock()
	})
}

// Reload closes the old connection and replaces global.GVA_DB; the enforcer
// must follow it instead of staying bound to the closed connection.
func TestGetCasbinFollowsReplacedDatabase(t *testing.T) {
	resetCasbinForTest(t)
	oldDB := openCasbinTestDB(t, "old.db", gormadapter.CasbinRule{Ptype: "p", V0: "888", V1: "/old", V2: "GET"})
	global.GVA_DB = oldDB
	first := GetCasbin()
	require.NotNil(t, first)
	ok, err := first.Enforce("888", "/old", "GET")
	require.NoError(t, err)
	require.True(t, ok)
	require.Same(t, first, GetCasbin(), "same connection keeps the same enforcer")

	newDB := openCasbinTestDB(t, "new.db", gormadapter.CasbinRule{Ptype: "p", V0: "888", V1: "/new", V2: "GET"})
	raw, err := oldDB.DB()
	require.NoError(t, err)
	require.NoError(t, raw.Close())
	global.GVA_DB = newDB

	e := GetCasbin()
	require.NotSame(t, first, e)
	require.NoError(t, e.LoadPolicy())
	ok, err = e.Enforce("888", "/new", "GET")
	require.NoError(t, err)
	require.True(t, ok)
	_, err = e.AddPolicy("888", "/added", "POST")
	require.NoError(t, err)
	var count int64
	require.NoError(t, newDB.Model(&gormadapter.CasbinRule{}).Where("v1 = ?", "/added").Count(&count).Error)
	require.EqualValues(t, 1, count)
}

// Before web initialization there is no database; once it exists the
// enforcer must be built instead of staying nil until a restart.
func TestGetCasbinBuildsOnceDatabaseAppears(t *testing.T) {
	resetCasbinForTest(t)
	global.GVA_DB = nil
	require.Nil(t, GetCasbin())

	global.GVA_DB = openCasbinTestDB(t, "init.db", gormadapter.CasbinRule{Ptype: "p", V0: "888", V1: "/x", V2: "GET"})
	e := GetCasbin()
	require.NotNil(t, e)
	ok, err := e.Enforce("888", "/x", "GET")
	require.NoError(t, err)
	require.True(t, ok)
}
