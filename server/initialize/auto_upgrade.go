package initialize

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// AutoUpgrade brings an existing database up to what this release needs
// without changing or removing anything: missing tables, columns and indexes
// are added when auto-migrate is off, and module access is registered when
// its manifest changed. An error means the service must not start.
func AutoUpgrade(ctx context.Context) error {
	if global.GVA_DB == nil {
		return nil
	}
	logger := global.GVA_LOG
	if logger == nil {
		logger = zap.NewNop()
	}
	sys := global.GVA_CONFIG.System
	if err := runAutoUpgrade(ctx, global.GVA_DB, sys, logger, defaultAccessSteps(global.GVA_DB), time.Now()); err != nil {
		return err
	}
	if sys.DisableAutoMigrate && !sys.DisableAutoUpgrade {
		// Read-only confirmation that nothing the release needs is still missing.
		checkManagedFileSchema()
		checkBlogSchema()
	}
	return nil
}

func runAutoUpgrade(ctx context.Context, db *gorm.DB, sys config.System, logger *zap.Logger, steps []accessStep, now time.Time) error {
	if db == nil || sys.DisableAutoUpgrade {
		return nil
	}
	var changes schemaChanges
	if sys.DisableAutoMigrate {
		var err error
		changes, err = upgradeSchema(db.WithContext(ctx), managedModels())
		if err != nil {
			return err
		}
	}
	access, err := upgradeAccess(ctx, db, autoUpgradeAuthorityID, steps, now)
	if err != nil {
		return err
	}
	if access.SkippedNoAuthority {
		logger.Warn(fmt.Sprintf("自动升级：角色 %d 不存在，跳过权限登记", autoUpgradeAuthorityID))
	}
	logger.Info(upgradeSummary(changes, access))
	return nil
}

func upgradeSummary(schema schemaChanges, access accessResult) string {
	var parts []string
	if len(schema.CreatedTables) > 0 {
		parts = append(parts, "新建表 "+strings.Join(schema.CreatedTables, ", "))
	}
	if n := len(schema.AddedColumns); n > 0 {
		parts = append(parts, fmt.Sprintf("补字段 %d 个（%s）", n, strings.Join(schema.AddedColumns, ", ")))
	}
	if n := len(schema.AddedIndexes); n > 0 {
		parts = append(parts, fmt.Sprintf("补索引 %d 个（%s）", n, strings.Join(schema.AddedIndexes, ", ")))
	}
	if len(access.Applied) > 0 {
		parts = append(parts, "登记 "+strings.Join(access.Applied, ", "))
	}
	if len(parts) == 0 {
		return "自动升级：无需升级"
	}
	return "自动升级完成：" + strings.Join(parts, "；")
}
