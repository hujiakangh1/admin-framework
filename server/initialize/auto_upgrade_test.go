package initialize

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func observedLogger() (*zap.Logger, *observer.ObservedLogs) {
	core, logs := observer.New(zapcore.InfoLevel)
	return zap.New(core), logs
}

func TestRunAutoUpgradeDoesNothingWhenDisabled(t *testing.T) {
	db := newUpgradeTestDB(t)
	logger, _ := observedLogger()
	calls := 0
	err := runAutoUpgrade(context.Background(), db, config.System{DisableAutoUpgrade: true, DisableAutoMigrate: true},
		logger, []accessStep{countingStep("a", 1, &calls, nil)}, time.Now())
	require.NoError(t, err)
	require.Zero(t, calls)
	tables, err := db.Migrator().GetTables()
	require.NoError(t, err)
	require.Empty(t, tables)
}

func TestRunAutoUpgradeSkipsSchemaWhenAutoMigrateEnabled(t *testing.T) {
	db := newUpgradeTestDB(t)
	// Only what upgradeAccess reads, as if RegisterTables had run without roles.
	require.NoError(t, db.AutoMigrate(&system.SysAuthority{}, &system.SysUpgradeRecord{}))
	logger, logs := observedLogger()
	calls := 0
	err := runAutoUpgrade(context.Background(), db, config.System{DisableAutoMigrate: false},
		logger, []accessStep{countingStep("a", 1, &calls, nil)}, time.Now())
	require.NoError(t, err)
	require.Zero(t, calls)
	require.False(t, db.Migrator().HasTable("kdlx_schedules"))
	warns := logs.FilterLevelExact(zapcore.WarnLevel).All()
	require.Len(t, warns, 1)
	require.Equal(t, "自动升级：角色 888 不存在，跳过权限登记", warns[0].Message)
}

func TestRunAutoUpgradeLogsSummary(t *testing.T) {
	db := newUpgradeTestDB(t)
	_, err := upgradeSchema(db, managedModels())
	require.NoError(t, err)
	require.NoError(t, db.Create(&system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}).Error)
	require.NoError(t, db.Migrator().DropTable("kdlx_schedules"))

	sys := config.System{DisableAutoMigrate: true}
	steps := defaultAccessStepsWith(db, func() error { return nil })
	logger, logs := observedLogger()
	require.NoError(t, runAutoUpgrade(context.Background(), db, sys, logger, steps, time.Now()))
	infos := logs.FilterLevelExact(zapcore.InfoLevel).All()
	require.Len(t, infos, 1)
	require.True(t, strings.HasPrefix(infos[0].Message, "自动升级完成："), infos[0].Message)
	require.Contains(t, infos[0].Message, "kdlx_schedules")
	require.Contains(t, infos[0].Message, "登记 integration-access")

	logger, logs = observedLogger()
	require.NoError(t, runAutoUpgrade(context.Background(), db, sys, logger, defaultAccessStepsWith(db, func() error { return nil }), time.Now()))
	infos = logs.FilterLevelExact(zapcore.InfoLevel).All()
	require.Len(t, infos, 1)
	require.Equal(t, "自动升级：无需升级", infos[0].Message)
}

func TestAutoUpgradeSkipsWithoutDatabase(t *testing.T) {
	prev := global.GVA_DB
	global.GVA_DB = nil
	t.Cleanup(func() { global.GVA_DB = prev })
	require.NoError(t, AutoUpgrade(context.Background()))
}

func TestUpgradeSummaryFormats(t *testing.T) {
	require.Equal(t, "自动升级完成：登记 integration-access",
		upgradeSummary(schemaChanges{}, accessResult{Applied: []string{"integration-access"}}))
	require.Equal(t, "自动升级：无需升级", upgradeSummary(schemaChanges{}, accessResult{Unchanged: []string{"a"}}))
	require.Equal(t,
		"自动升级完成：新建表 a, b；补字段 1 个（t.c）；补索引 2 个（t.i1, t.i2）；登记 integration-access, blog-access",
		upgradeSummary(
			schemaChanges{CreatedTables: []string{"a", "b"}, AddedColumns: []string{"t.c"}, AddedIndexes: []string{"t.i1", "t.i2"}},
			accessResult{Applied: []string{"integration-access", "blog-access"}},
		))
}
