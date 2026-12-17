package initialize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"gorm.io/gorm"
)

// autoUpgradeAuthorityID is the super-admin role that release upgrades grant
// new module access to.
const autoUpgradeAuthorityID uint = 888

// accessStep is one module's access registration. Apply runs only when the
// fingerprint of Manifest differs from the one recorded last time.
type accessStep struct {
	Key      string
	Manifest any
	Apply    func(ctx context.Context) error
}

type accessResult struct {
	Applied            []string
	Unchanged          []string
	SkippedNoAuthority bool
}

type integrationAccessManifest struct {
	APIs     []system.SysApi
	Menus    []system.SysBaseMenu
	Policies []gormadapter.CasbinRule
}

type blogAccessManifest struct {
	APIs           []system.SysApi
	Menus          []system.SysBaseMenu
	Policies       []gormadapter.CasbinRule
	PublicGETPaths []string
}

func defaultAccessSteps(db *gorm.DB) []accessStep {
	return defaultAccessStepsWith(db, nil)
}

// defaultAccessStepsWith builds the release access steps. A nil reload keeps
// each provisioner's default Casbin refresh.
func defaultAccessStepsWith(db *gorm.DB, reload func() error) []accessStep {
	integration := integrationService.NewProvisioner(db, autoUpgradeAuthorityID)
	blog := blogService.NewProvisioner(db, autoUpgradeAuthorityID)
	if reload != nil {
		integration.SetPolicyReloader(reload)
		blog.SetPolicyReloader(reload)
	}
	return []accessStep{
		{
			Key: "integration-access",
			Manifest: integrationAccessManifest{
				APIs:     integrationService.IntegrationAPIs,
				Menus:    integrationService.IntegrationMenus,
				Policies: integrationService.IntegrationPolicies(autoUpgradeAuthorityID),
			},
			Apply: integration.Apply,
		},
		{
			Key: "blog-access",
			Manifest: blogAccessManifest{
				APIs:           blogService.BlogAPIs,
				Menus:          blogService.BlogMenus,
				Policies:       blogService.BlogPolicies(autoUpgradeAuthorityID),
				PublicGETPaths: blogService.PublicGETPaths(),
			},
			Apply: blog.Apply,
		},
	}
}

func manifestFingerprint(manifest any) (string, error) {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// upgradeAccess applies each step whose manifest changed since it was last
// recorded. A step is recorded only after its Apply succeeds, so a failed
// release retries it on the next start.
func upgradeAccess(ctx context.Context, db *gorm.DB, authorityID uint, steps []accessStep, now time.Time) (accessResult, error) {
	var result accessResult
	var authority system.SysAuthority
	err := db.WithContext(ctx).Where("authority_id = ?", authorityID).First(&authority).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		result.SkippedNoAuthority = true
		return result, nil
	}
	if err != nil {
		return result, fmt.Errorf("自动登记查询角色 %d 失败: %w", authorityID, err)
	}

	for _, step := range steps {
		fingerprint, err := manifestFingerprint(step.Manifest)
		if err != nil {
			return result, fmt.Errorf("自动登记 %s 失败: %w", step.Key, err)
		}
		var record system.SysUpgradeRecord
		err = db.WithContext(ctx).Where("`key` = ?", step.Key).First(&record).Error
		switch {
		case err == nil && record.Fingerprint == fingerprint:
			result.Unchanged = append(result.Unchanged, step.Key)
			continue
		case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
			return result, fmt.Errorf("自动登记 %s 失败: %w", step.Key, err)
		}
		if err := step.Apply(ctx); err != nil {
			return result, fmt.Errorf("自动登记 %s 失败: %w", step.Key, err)
		}
		if err := saveUpgradeRecord(ctx, db, step.Key, fingerprint, now); err != nil {
			return result, fmt.Errorf("自动登记 %s 失败: %w", step.Key, err)
		}
		result.Applied = append(result.Applied, step.Key)
	}
	return result, nil
}

func saveUpgradeRecord(ctx context.Context, db *gorm.DB, key, fingerprint string, now time.Time) error {
	record := system.SysUpgradeRecord{Key: key}
	if err := db.WithContext(ctx).Where(system.SysUpgradeRecord{Key: key}).
		Attrs(system.SysUpgradeRecord{Fingerprint: fingerprint, AppliedAt: now}).
		FirstOrCreate(&record).Error; err != nil {
		return err
	}
	return db.WithContext(ctx).Model(&record).Updates(map[string]any{
		"fingerprint": fingerprint,
		"applied_at":  now,
	}).Error
}
