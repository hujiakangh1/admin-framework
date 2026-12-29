package integration

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

// beisenServer accepts the secret "right-secret" and knows organization 5.
func beisenServer(t *testing.T) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			fmt.Fprint(w, `{"code":"200","data":[{"oId":5}]}`)
			return
		}
		body := make([]byte, 1024)
		n, _ := r.Body.Read(body)
		if !strings.Contains(string(body[:n]), "right-secret") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"access_token":"t"}`)
	}))
	t.Cleanup(server.Close)
	return server
}

func beisenRequest(url, secret string) integrationReq.SaveConfigReq {
	return integrationReq.SaveConfigReq{Name: "北森", SystemType: integrationModel.SystemTypeBeisen, BaseURL: url, AppKey: "app", AppSecret: secret, ExtraConfigJSON: `{"rootOrgId":5}`, IsActive: true, IsDefault: true}
}

func TestSaveAndTestBeisenConnection(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec(testSecretKey)
	require.NoError(t, err)
	service := NewKingdeeLingxingConfigService(db, codec, nil, nil)
	server := beisenServer(t)

	req := beisenRequest(server.URL, "right-secret")
	req.ExtraConfigJSON = "{}"
	_, err = service.SaveConfig(req)
	require.EqualError(t, err, "rootOrgId must be a positive number")

	saved, err := service.SaveConfig(beisenRequest(server.URL, "right-secret"))
	require.NoError(t, err)
	require.NoError(t, service.TestConnection(integrationReq.TestConnectionReq{ID: saved.ID, SystemType: integrationModel.SystemTypeBeisen}))
	require.NoError(t, service.SetDefaultConfig(integrationReq.SetDefaultConfigReq{ID: saved.ID, SystemType: integrationModel.SystemTypeBeisen}))

	wrong, err := service.SaveConfig(beisenRequest(server.URL, "wrong-secret"))
	require.NoError(t, err)
	err = service.TestConnection(integrationReq.TestConnectionReq{ID: wrong.ID})
	require.ErrorContains(t, err, "auth_failed: ")
	require.NotContains(t, err.Error(), "wrong-secret")
}

func TestNewBeisenClient(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)

	_, _, err := NewBeisenClient(db, 0)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	require.ErrorContains(t, err, "no active default connection for beisen")
	_, _, err = NewBeisenClient(db, 99)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	kingdee := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, IsActive: true, IsDefault: true})
	_, _, err = NewBeisenClient(db, kingdee.ID)
	require.ErrorIs(t, err, ErrInvalidSyncRequest)
	require.ErrorContains(t, err, "is not a beisen connection")
}

func TestBeisenCallsAreNotCountedAsKingdee(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	codec, err := NewSecretCodec(testSecretKey)
	require.NoError(t, err)
	saved, err := NewKingdeeLingxingConfigService(db, codec, nil, nil).SaveConfig(beisenRequest(beisenServer(t).URL, "right-secret"))
	require.NoError(t, err)

	client, config, err := NewBeisenClient(db, 0)
	require.NoError(t, err)
	require.Equal(t, saved.ID, config.ID)
	require.NoError(t, client.TestConnection(context.Background()))
	var rows int64
	require.NoError(t, db.Model(&integrationModel.HubAPIUsage{}).Count(&rows).Error)
	require.Zero(t, rows)
}

// feishuServer accepts the secret "right-secret".
func feishuServer(t *testing.T) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "right-secret") {
			fmt.Fprintf(w, `{"code":10014,"msg":%q}`, string(body))
			return
		}
		fmt.Fprint(w, `{"code":0,"msg":"ok","tenant_access_token":"t","expire":7200}`)
	}))
	t.Cleanup(server.Close)
	return server
}

func feishuRequest(url, secret string) integrationReq.SaveConfigReq {
	return integrationReq.SaveConfigReq{Name: "飞书", SystemType: integrationModel.SystemTypeFeishu, BaseURL: url, AppKey: "cli_test_app", AppSecret: secret, ExtraConfigJSON: "{}", IsActive: true, IsDefault: true}
}

func TestSaveAndTestFeishuConnection(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec(testSecretKey)
	require.NoError(t, err)
	service := NewKingdeeLingxingConfigService(db, codec, nil, nil)
	server := feishuServer(t)

	saved, err := service.SaveConfig(feishuRequest(server.URL, "right-secret"))
	require.NoError(t, err)
	require.Equal(t, MaskSecret("cli_test_app"), saved.AppKey)
	require.Equal(t, "****", saved.AppSecret)
	require.NoError(t, service.TestConnection(integrationReq.TestConnectionReq{ID: saved.ID, SystemType: integrationModel.SystemTypeFeishu}))
	require.NoError(t, service.SetDefaultConfig(integrationReq.SetDefaultConfigReq{ID: saved.ID, SystemType: integrationModel.SystemTypeFeishu}))

	wrong, err := service.SaveConfig(feishuRequest(server.URL, "wrong-secret"))
	require.NoError(t, err)
	err = service.TestConnection(integrationReq.TestConnectionReq{ID: wrong.ID})
	require.EqualError(t, err, "auth_failed: feishu rejected the app (code 10014); check the App ID, App Secret and app settings")
}

func TestNewFeishuClient(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)

	_, _, err := NewFeishuClient(db, 0)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	require.ErrorContains(t, err, "no active default connection for feishu")
	_, _, err = NewFeishuClient(db, 99)
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	kingdee := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, IsActive: true, IsDefault: true})
	_, _, err = NewFeishuClient(db, kingdee.ID)
	require.ErrorIs(t, err, ErrInvalidSyncRequest)
	require.ErrorContains(t, err, "is not a feishu connection")
}

func TestFeishuCallsAreNotCountedAsKingdee(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	codec, err := NewSecretCodec(testSecretKey)
	require.NoError(t, err)
	saved, err := NewKingdeeLingxingConfigService(db, codec, nil, nil).SaveConfig(feishuRequest(feishuServer(t).URL, "right-secret"))
	require.NoError(t, err)

	client, config, err := NewFeishuClient(db, 0)
	require.NoError(t, err)
	require.Equal(t, saved.ID, config.ID)
	require.NoError(t, client.TestConnection(context.Background()))
	var rows int64
	require.NoError(t, db.Model(&integrationModel.HubAPIUsage{}).Count(&rows).Error)
	require.Zero(t, rows)
}
