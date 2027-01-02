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
	"github.com/flipped-aurora/gin-vue-admin/server/service/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/standardcost"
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

// accessManifest is what the fingerprint covers: only the values the
// provisioners write, so a new field on SysApi/SysBaseMenu/CasbinRule or a
// changed JSON tag does not trigger a re-apply on its own.
type accessManifest struct {
	APIs            []accessAPI    `json:"apis"`
	Menus           []accessMenu   `json:"menus"`
	Policies        []accessPolicy `json:"policies"`
	PublicGETPaths  []string       `json:"publicGetPaths,omitempty"`
	PublicPOSTPaths []string       `json:"publicPostPaths,omitempty"`
}

type accessAPI struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Group       string `json:"group"`
	Description string `json:"description"`
}

type accessMenu struct {
	Level     uint   `json:"level"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Component string `json:"component"`
	Sort      int    `json:"sort"`
	Hidden    bool   `json:"hidden"`
	Title     string `json:"title"`
	Icon      string `json:"icon"`
	KeepAlive bool   `json:"keepAlive"`
}

type accessPolicy struct {
	Ptype string `json:"ptype"`
	V0    string `json:"v0"`
	V1    string `json:"v1"`
	V2    string `json:"v2"`
}

func accessProjection(apis []system.SysApi, menus []system.SysBaseMenu, policies []gormadapter.CasbinRule, publicGETPaths, publicPOSTPaths []string) accessManifest {
	m := accessManifest{PublicGETPaths: publicGETPaths, PublicPOSTPaths: publicPOSTPaths}
	for _, a := range apis {
		m.APIs = append(m.APIs, accessAPI{Method: a.Method, Path: a.Path, Group: a.ApiGroup, Description: a.Description})
	}
	for _, menu := range menus {
		m.Menus = append(m.Menus, accessMenu{
			Level: menu.MenuLevel, Name: menu.Name, Path: menu.Path, Component: menu.Component,
			Sort: menu.Sort, Hidden: menu.Hidden, Title: menu.Meta.Title, Icon: menu.Meta.Icon, KeepAlive: menu.Meta.KeepAlive,
		})
	}
	for _, p := range policies {
		m.Policies = append(m.Policies, accessPolicy{Ptype: p.Ptype, V0: p.V0, V1: p.V1, V2: p.V2})
	}
	return m
}

func defaultAccessSteps(db *gorm.DB) []accessStep {
	return defaultAccessStepsWith(db, nil)
}

// defaultAccessStepsWith builds the release access steps. A nil reload keeps
// each provisioner's default Casbin refresh.
func defaultAccessStepsWith(db *gorm.DB, reload func() error) []accessStep {
	integration := integrationService.NewProvisioner(db, autoUpgradeAuthorityID)
	blog := blogService.NewProvisioner(db, autoUpgradeAuthorityID)
	rd := integrationService.NewAccessProvisioner(db, autoUpgradeAuthorityID, rdproject.APIs, rdproject.Menus)
	cost := integrationService.NewAccessProvisioner(db, autoUpgradeAuthorityID, standardcost.APIs, standardcost.Menus)
	short := integrationService.NewAccessProvisioner(db, autoUpgradeAuthorityID, shortage.APIs, shortage.Menus)
	if reload != nil {
		short.SetPolicyReloader(reload)
		cost.SetPolicyReloader(reload)
		rd.SetPolicyReloader(reload)
		integration.SetPolicyReloader(reload)
		blog.SetPolicyReloader(reload)
	}
	return []accessStep{
		{
			Key: "integration-access",
			Manifest: accessProjection(
				integrationService.IntegrationAPIs,
				integrationService.IntegrationMenus,
				integrationService.IntegrationPolicies(autoUpgradeAuthorityID),
				nil, nil,
			),
			Apply: integration.Apply,
		},
		{
			Key: "blog-access",
			Manifest: accessProjection(
				blogService.BlogAPIs,
				blogService.BlogMenus,
				blogService.BlogPolicies(autoUpgradeAuthorityID),
				blogService.PublicGETPaths(),
				blogService.PublicPOSTPaths(),
			),
			Apply: blog.Apply,
		},
		{
			Key: "rd-access",
			Manifest: accessProjection(
				rdproject.APIs,
				rdproject.Menus,
				integrationService.AccessPolicies(autoUpgradeAuthorityID, rdproject.APIs),
				nil, nil,
			),
			Apply: rd.Apply,
		},
		{
			Key: "cost-access",
			Manifest: accessProjection(
				standardcost.APIs,
				standardcost.Menus,
				integrationService.AccessPolicies(autoUpgradeAuthorityID, standardcost.APIs),
				nil, nil,
			),
			Apply: cost.Apply,
		},
		{
			Key: "shortage-access",
			Manifest: accessProjection(
				shortage.APIs,
				shortage.Menus,
				integrationService.AccessPolicies(autoUpgradeAuthorityID, shortage.APIs),
				nil, nil,
			),
			Apply: short.Apply,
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
		err = db.WithContext(ctx).Where(&system.SysUpgradeRecord{Key: step.Key}).First(&record).Error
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
