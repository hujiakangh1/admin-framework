package initialize

import (
	"context"
	"errors"
	"testing"
	"time"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newAccessTestDB(t *testing.T, withAuthority bool) *gorm.DB {
	t.Helper()
	db := newUpgradeTestDB(t)
	_, err := upgradeSchema(db, managedModels())
	require.NoError(t, err)
	// casbin_rule is created by the Casbin adapter, not by the model lists.
	require.NoError(t, db.AutoMigrate(&gormadapter.CasbinRule{}))
	if withAuthority {
		require.NoError(t, db.Create(&system.SysAuthority{AuthorityId: 888, AuthorityName: "super"}).Error)
	}
	return db
}

func countingStep(key string, manifest any, calls *int, err error) accessStep {
	return accessStep{Key: key, Manifest: manifest, Apply: func(context.Context) error {
		*calls++
		return err
	}}
}

func upgradeRecord(t *testing.T, db *gorm.DB, key string) (system.SysUpgradeRecord, bool) {
	t.Helper()
	var rec system.SysUpgradeRecord
	err := db.Where("`key` = ?", key).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return rec, false
	}
	require.NoError(t, err)
	return rec, true
}

func TestUpgradeAccessAppliesOnceAndRecordsFingerprint(t *testing.T) {
	db := newAccessTestDB(t, true)
	calls := 0
	steps := []accessStep{countingStep("a", map[string]int{"v": 1}, &calls, nil)}
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

	res, err := upgradeAccess(context.Background(), db, 888, steps, now)
	require.NoError(t, err)
	require.Equal(t, []string{"a"}, res.Applied)
	require.Empty(t, res.Unchanged)
	require.Equal(t, 1, calls)
	rec, ok := upgradeRecord(t, db, "a")
	require.True(t, ok)
	require.Regexp(t, "^[0-9a-f]{64}$", rec.Fingerprint)

	res, err = upgradeAccess(context.Background(), db, 888, steps, now.Add(time.Hour))
	require.NoError(t, err)
	require.Empty(t, res.Applied)
	require.Equal(t, []string{"a"}, res.Unchanged)
	require.Equal(t, 1, calls)
}

func TestUpgradeAccessReappliesWhenManifestChanges(t *testing.T) {
	db := newAccessTestDB(t, true)
	calls := 0
	now := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	_, err := upgradeAccess(context.Background(), db, 888, []accessStep{countingStep("a", map[string]int{"v": 1}, &calls, nil)}, now)
	require.NoError(t, err)
	first, _ := upgradeRecord(t, db, "a")

	res, err := upgradeAccess(context.Background(), db, 888, []accessStep{countingStep("a", map[string]int{"v": 2}, &calls, nil)}, now.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, []string{"a"}, res.Applied)
	require.Equal(t, 2, calls)
	second, _ := upgradeRecord(t, db, "a")
	require.NotEqual(t, first.Fingerprint, second.Fingerprint)
	require.True(t, second.AppliedAt.After(first.AppliedAt))

	var count int64
	require.NoError(t, db.Model(&system.SysUpgradeRecord{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestUpgradeAccessSkipsWithoutAuthority(t *testing.T) {
	db := newAccessTestDB(t, false)
	calls := 0
	res, err := upgradeAccess(context.Background(), db, 888, []accessStep{countingStep("a", 1, &calls, nil)}, time.Now())
	require.NoError(t, err)
	require.True(t, res.SkippedNoAuthority)
	require.Zero(t, calls)
	var count int64
	require.NoError(t, db.Model(&system.SysUpgradeRecord{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestUpgradeAccessDoesNotRecordFailedApply(t *testing.T) {
	db := newAccessTestDB(t, true)
	calls := 0
	_, err := upgradeAccess(context.Background(), db, 888, []accessStep{countingStep("a", 1, &calls, errors.New("boom"))}, time.Now())
	require.Error(t, err)
	require.Contains(t, err.Error(), "a")
	require.ErrorContains(t, err, "boom")
	_, ok := upgradeRecord(t, db, "a")
	require.False(t, ok)
}

func TestUpgradeAccessDoesNotReapplyUnchangedManifest(t *testing.T) {
	db := newAccessTestDB(t, true)
	steps := defaultAccessStepsWith(db, func() error { return nil })
	res, err := upgradeAccess(context.Background(), db, 888, steps, time.Now())
	require.NoError(t, err)
	require.Equal(t, []string{"integration-access", "blog-access"}, res.Applied)

	var menu system.SysBaseMenu
	require.NoError(t, db.Where("name = ?", "integrationSync").First(&menu).Error)
	linked := func() int64 {
		var n int64
		require.NoError(t, db.Model(&system.SysAuthorityMenu{}).
			Where("sys_base_menu_id = ? AND sys_authority_authority_id = ?", menu.ID, 888).Count(&n).Error)
		return n
	}
	require.EqualValues(t, 1, linked())
	require.NoError(t, db.Where("sys_base_menu_id = ?", menu.ID).Delete(&system.SysAuthorityMenu{}).Error)

	res, err = upgradeAccess(context.Background(), db, 888, defaultAccessStepsWith(db, func() error { return nil }), time.Now())
	require.NoError(t, err)
	require.Contains(t, res.Unchanged, "integration-access")
	require.Zero(t, linked())
}
