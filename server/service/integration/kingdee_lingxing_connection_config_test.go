package integration

import (
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

func TestConfigRejectsUnsafeAddressAndOptions(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)
	for _, tc := range []struct{ name, address, options string }{
		{"relative", "/k3cloud", ""},
		{"userinfo", "https://user:password@example.com", ""},
		{"query", "https://example.com?secret=value", ""},
		{"fragment", "https://example.com#secret", ""},
		{"scheme", "file:///config", ""},
		{"invalid json", "https://example.com", "{"},
		{"secret in options", "https://example.com", `{"appSecret":"do-not-store"}`},
		{"unknown mode", "https://example.com", `{"authMode":"unknown"}`},
		{"invalid locale", "https://example.com", `{"lcid":-1}`},
		{"trailing json", "https://example.com", `{} {}`},
		{"case-sensitive field", "https://example.com", `{"authmode":"app"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "test", SystemType: "kingdee", BaseURL: tc.address, ExtraConfigJSON: tc.options})
			require.Error(t, err)
			require.NotContains(t, err.Error(), "do-not-store")
		})
	}
	var count int64
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingConfig{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestExplicitConfigEditPreservesStoredCredentials(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)
	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "test", SystemType: "kingdee", BaseURL: "https://example.com/k3cloud", AppKey: "application-id", AppSecret: "secret-value", Username: "api-user", Password: "password-value"})
	require.NoError(t, err)
	var before, after integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&before, created.ID).Error)
	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "renamed", SystemType: "kingdee", BaseURL: created.BaseURL, AppKey: created.AppKey, PreserveSecrets: true})
	require.NoError(t, err)
	require.NoError(t, db.First(&after, created.ID).Error)
	require.Equal(t, before.AppKey, after.AppKey)
	require.Equal(t, before.AppSecretEncrypted, after.AppSecretEncrypted)
	require.Equal(t, before.UsernameEncrypted, after.UsernameEncrypted)
	require.Equal(t, before.PasswordEncrypted, after.PasswordEncrypted)

	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "test", SystemType: "lingxing", BaseURL: created.BaseURL})
	require.Error(t, err)

	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "moved", SystemType: "kingdee", BaseURL: "https://new-endpoint.example.com", AppKey: created.AppKey, PreserveSecrets: true})
	require.EqualError(t, err, "credentials must be re-entered when baseUrl changes")

	_, err = svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "test", SystemType: "kingdee", BaseURL: created.BaseURL, AppSecret: "replacement", PreserveSecrets: true})
	require.EqualError(t, err, "preserveSecrets cannot be combined with credential values")

	rotated, err := svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "moved", SystemType: "kingdee", BaseURL: "https://new-endpoint.example.com", AppKey: "rotated-app-id", AppSecret: "rotated-app-secret", Username: "rotated-user", Password: "rotated-password"})
	require.NoError(t, err)
	require.Equal(t, "https://new-endpoint.example.com", rotated.BaseURL)
}

func TestConfigEditWithWrongKeyFailsWithoutChangingCiphertext(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)
	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "test", SystemType: "lingxing", BaseURL: "https://example.com", AppSecret: "saved-secret"})
	require.NoError(t, err)
	other, err := NewSecretCodec("abcdef0123456789abcdef0123456789")
	require.NoError(t, err)
	wrongKeyService := NewKingdeeLingxingConfigService(db, other, nil, nil)
	_, err = wrongKeyService.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "changed", SystemType: "lingxing", BaseURL: created.BaseURL, PreserveSecrets: true})
	require.Error(t, err)
	var stored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&stored, created.ID).Error)
	require.Equal(t, "test", stored.Name)
}

func TestConfigAllowsAsteriskCredentialsWithExplicitPreservation(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "literal-mask", SystemType: "kingdee", BaseURL: "https://example.com", Password: "****"})
	require.NoError(t, err)

	updated, err := svc.SaveConfig(integrationReq.SaveConfigReq{ID: created.ID, Name: "literal-mask", SystemType: "kingdee", BaseURL: created.BaseURL, Password: "ab****ef"})
	require.NoError(t, err)
	var stored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&stored, updated.ID).Error)
	password, err := codec.Decrypt(stored.PasswordEncrypted)
	require.NoError(t, err)
	require.Equal(t, "ab****ef", password)
}

func TestConfigListDoesNotExposeLegacySensitiveOptions(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	stored := integrationModel.KingdeeLingxingConfig{Name: "legacy", SystemType: "kingdee", BaseURL: "https://user:private-password@example.com?token=private-token", ExtraConfigJSON: `{"appSecret":"private-secret"}`, AppSecretEncrypted: "invalid-old-ciphertext"}
	require.NoError(t, db.Create(&stored).Error)
	svc := NewKingdeeLingxingConfigService(db, nil, nil, nil)
	list, _, err := svc.GetConfigList(integrationReq.ConfigListReq{})
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotContains(t, list[0].BaseURL, "private-password")
	require.NotContains(t, list[0].BaseURL, "private-token")
	require.NotContains(t, list[0].ExtraConfigJSON, "private-secret")
	require.Equal(t, "****", list[0].AppSecret)
}
