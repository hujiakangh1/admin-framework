package integration

import (
	"fmt"
	"sync"
	"testing"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSaveConfigEncryptsAndMasksSecrets(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{
		Name: "金蝶默认", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3.example.com",
		AppKey: "app-key", AppSecret: "app-secret", Username: "admin", Password: "secret", IsActive: true, IsDefault: true,
	})
	require.NoError(t, err)
	require.Equal(t, "ap****ey", created.AppKey)
	require.Equal(t, "ap****et", created.AppSecret)
	require.Equal(t, "ad****in", created.Username)
	require.Equal(t, "se****et", created.Password)

	var stored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&stored, created.ID).Error)
	require.NotEqual(t, "app-secret", stored.AppSecretEncrypted)
	require.NotEqual(t, "admin", stored.UsernameEncrypted)
	require.NotEqual(t, "secret", stored.PasswordEncrypted)
}

func TestSetDefaultConfigKeepsOneDefaultPerSystemType(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	first, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "领星1", SystemType: integrationModel.SystemTypeLingxing, BaseURL: "https://lx1.example.com", IsActive: true, IsDefault: true})
	require.NoError(t, err)
	second, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "领星2", SystemType: integrationModel.SystemTypeLingxing, BaseURL: "https://lx2.example.com", IsActive: true, IsDefault: true})
	require.NoError(t, err)

	var firstStored integrationModel.KingdeeLingxingConfig
	var secondStored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&firstStored, first.ID).Error)
	require.NoError(t, db.First(&secondStored, second.ID).Error)
	require.False(t, firstStored.IsDefault)
	require.True(t, secondStored.IsDefault)
}

func TestGetConfigListFiltersByKeyword(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{Name: "金蝶默认", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3.example.com", IsActive: true})
	require.NoError(t, err)
	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{Name: "领星默认", SystemType: integrationModel.SystemTypeLingxing, BaseURL: "https://lx.example.com", IsActive: true})
	require.NoError(t, err)

	list, total, err := svc.GetConfigList(integrationReq.ConfigListReq{PageInfo: commonReq.PageInfo{Page: 1, PageSize: 10, Keyword: "k3"}})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, "金蝶默认", list[0].Name)
}

func TestSaveConfigPreservesEncryptedSecretsWhenUpdateOmitsSecrets(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{
		Name: "金蝶默认", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3.example.com",
		AppSecret: "app-secret", Username: "admin", Password: "secret", IsActive: true,
	})
	require.NoError(t, err)

	var before integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&before, created.ID).Error)

	updated, err := svc.SaveConfig(integrationReq.SaveConfigReq{
		ID: created.ID, Name: "金蝶更新", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3-new.example.com", IsActive: true,
	})
	require.NoError(t, err)
	require.Equal(t, "金蝶更新", updated.Name)
	require.Equal(t, "ap****et", updated.AppSecret)
	require.Equal(t, "ad****in", updated.Username)
	require.Equal(t, "se****et", updated.Password)

	var after integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&after, created.ID).Error)
	require.Equal(t, before.AppSecretEncrypted, after.AppSecretEncrypted)
	require.Equal(t, before.UsernameEncrypted, after.UsernameEncrypted)
	require.Equal(t, before.PasswordEncrypted, after.PasswordEncrypted)
}

func TestSaveConfigReturnsExplicitErrorWhenCodecMissingAndEncryptionNeeded(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingConfigService(db, nil, nil, nil)

	_, err := svc.SaveConfig(integrationReq.SaveConfigReq{
		Name: "金蝶默认", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3.example.com",
		Password: "secret", IsActive: true,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "secret codec is required")
}

func TestSetDefaultConfigRejectsInvalidSystemType(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingConfigService(db, nil, nil, nil)

	err := svc.SetDefaultConfig(integrationReq.SetDefaultConfigReq{ID: 1, SystemType: "erp"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid systemType")
}

func TestConcurrentSaveConfigKeepsOneActiveDefaultPerSystemType(t *testing.T) {
	db := newSharedIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)
			_, err := svc.SaveConfig(integrationReq.SaveConfigReq{
				Name:       fmt.Sprintf("领星并发默认%d", i),
				SystemType: integrationModel.SystemTypeLingxing,
				BaseURL:    fmt.Sprintf("https://lx-concurrent-%d.example.com", i),
				IsActive:   true,
				IsDefault:  true,
			})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	var defaultCount int64
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingConfig{}).
		Where("system_type = ? AND is_active = ? AND is_default = ?", integrationModel.SystemTypeLingxing, true, true).
		Count(&defaultCount).Error)
	require.Equal(t, int64(1), defaultCount)
}

func newSharedIntegrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	return db
}
