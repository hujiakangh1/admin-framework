package integration

import (
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const testSecretKey = "0123456789abcdef0123456789abcdef"

func saveKingdeeConnection(t *testing.T, db *gorm.DB, config integrationModel.KingdeeLingxingConfig) integrationModel.KingdeeLingxingConfig {
	t.Helper()
	codec, err := NewSecretCodec(testSecretKey)
	require.NoError(t, err)
	config.AppSecretEncrypted, err = codec.Encrypt("secret-value")
	require.NoError(t, err)
	config.UsernameEncrypted, err = codec.Encrypt("user")
	require.NoError(t, err)
	config.BaseURL, config.Name = "https://example.test/K3Cloud", "test"
	require.NoError(t, db.Create(&config).Error)
	return config
}

func TestNewKingdeeClient(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)

	_, _, err := NewKingdeeClient(db, 0)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	_, _, err = NewKingdeeClient(db, 99)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)

	usual := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, AccountID: "usual", IsActive: true, IsDefault: true})
	other := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, AccountID: "test-account"})
	lingxing := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeLingxing, IsActive: true, IsDefault: true})

	client, config, err := NewKingdeeClient(db, 0)
	require.NoError(t, err)
	require.NotNil(t, client)
	require.Equal(t, usual.ID, config.ID)

	_, config, err = NewKingdeeClient(db, other.ID)
	require.NoError(t, err)
	require.Equal(t, "test-account", config.AccountID)

	_, _, err = NewKingdeeClient(db, lingxing.ID)
	require.ErrorIs(t, err, ErrInvalidSyncRequest)

	t.Setenv("INTEGRATION_SECRET_KEY", "abcdef0123456789abcdef0123456789")
	_, _, err = NewKingdeeClient(db, 0)
	require.ErrorContains(t, err, "credential decryption failed")
	require.NotContains(t, err.Error(), usual.AppSecretEncrypted)
}

func TestNewReadOnlyKingdeeClientNeedsAnExplicitConnection(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	usual := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, IsActive: true, IsDefault: true})
	lingxing := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeLingxing})

	_, err := NewReadOnlyKingdeeClient(db, 0)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	_, err = NewReadOnlyKingdeeClient(db, lingxing.ID)
	require.ErrorIs(t, err, ErrInvalidSyncRequest)
	client, err := NewReadOnlyKingdeeClient(db, usual.ID)
	require.NoError(t, err)
	require.NotNil(t, client)
}
