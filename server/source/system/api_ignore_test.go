package system

import (
	"context"
	"sort"
	"testing"

	sysModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInitAPIgnoreInitializesExactBlogPublicGETPaths(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&sysModel.SysIgnoreApi{}))

	_, err = (&initApiIgnore{}).InitializeData(context.WithValue(context.Background(), "db", db))
	require.NoError(t, err)

	var paths []string
	require.NoError(t, db.Model(&sysModel.SysIgnoreApi{}).
		Where("method = ? AND path LIKE ?", "GET", "/public/%").
		Order("path").
		Pluck("path", &paths).Error)

	want := blogService.PublicGETPaths()
	sort.Strings(want)
	require.Equal(t, want, paths)

	paths = nil
	require.NoError(t, db.Model(&sysModel.SysIgnoreApi{}).
		Where("method = ? AND path LIKE ?", "POST", "/public/%").
		Pluck("path", &paths).Error)
	require.Equal(t, blogService.PublicPOSTPaths(), paths)
}
