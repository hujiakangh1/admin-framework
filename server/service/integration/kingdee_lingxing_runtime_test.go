package integration

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestParseManualSyncInput(t *testing.T) {
	input, err := ParseManualSyncInput(integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationReq.ManualSyncReq{StartTime: "2026-12-01T00:00:00+08:00", EndTime: "2026-12-02T00:00:00+08:00"})
	require.NoError(t, err)
	require.Equal(t, integrationModel.TriggerTypeManual, input.TriggerType)
	require.NotNil(t, input.StartTime)
	require.NotNil(t, input.EndTime)

	input, err = ParseManualSyncInput(integrationModel.SyncTypeWarehouseKingdeeToLingxing, integrationReq.ManualSyncReq{FullSync: true})
	require.NoError(t, err)
	require.True(t, input.FullSync)

	cases := map[string]struct {
		syncType string
		req      integrationReq.ManualSyncReq
	}{
		"bad time":           {integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationReq.ManualSyncReq{StartTime: "2026-12-01 00:00:00"}},
		"start after end":    {integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationReq.ManualSyncReq{StartTime: "2026-12-02T00:00:00Z", EndTime: "2026-12-01T00:00:00Z"}},
		"full sales order":   {integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationReq.ManualSyncReq{FullSync: true}},
		"time for warehouse": {integrationModel.SyncTypeWarehouseKingdeeToLingxing, integrationReq.ManualSyncReq{StartTime: "2026-12-01T00:00:00Z"}},
		"unknown sync type":  {"customer_sync", integrationReq.ManualSyncReq{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseManualSyncInput(tc.syncType, tc.req)
			require.ErrorIs(t, err, ErrInvalidSyncRequest)
		})
	}
}

func seedDefaultConfig(t *testing.T, db *gorm.DB, systemType string, active bool) {
	t.Helper()
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingConfig{Name: systemType, SystemType: systemType, BaseURL: "https://" + systemType + ".example.com", IsActive: active, IsDefault: true}).Error)
}

func countRunLogs(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRunLog{}).Count(&count).Error)
	return count
}

func staticFactory(kd kingdee.Client, lx lingxing.Client) ClientFactory {
	return func(kdConfig, lxConfig integrationModel.KingdeeLingxingConfig) (kingdee.Client, lingxing.Client, error) {
		return kd, lx, nil
	}
}

func TestRuntimeRequiresActiveDefaultConfigs(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	seedDefaultConfig(t, db, integrationModel.SystemTypeKingdee, true)
	seedDefaultConfig(t, db, integrationModel.SystemTypeLingxing, false)
	runtime := NewKingdeeLingxingRuntime(db, staticFactory(&fakeKingdeeWarehouseClient{}, &fakeLingxingWarehouseClient{}))

	_, err := runtime.Run(context.Background(), ManualSyncInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, TriggerType: integrationModel.TriggerTypeManual})
	require.ErrorIs(t, err, ErrRuntimeNotConfigured)
	require.Zero(t, countRunLogs(t, db))
}

type blockingKingdeeClient struct {
	fakeKingdeeWarehouseClient
	started chan struct{}
	release chan struct{}
}

func (b *blockingKingdeeClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) {
	close(b.started)
	<-b.release
	return nil, nil
}

func TestRuntimeRejectsConcurrentRunOfSameType(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	seedDefaultConfig(t, db, integrationModel.SystemTypeKingdee, true)
	seedDefaultConfig(t, db, integrationModel.SystemTypeLingxing, true)
	kd := &blockingKingdeeClient{started: make(chan struct{}), release: make(chan struct{})}
	runtime := NewKingdeeLingxingRuntime(db, staticFactory(kd, &fakeLingxingWarehouseClient{}))
	input := ManualSyncInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, TriggerType: integrationModel.TriggerTypeManual}

	done := make(chan error, 1)
	go func() {
		_, err := runtime.Run(context.Background(), input)
		done <- err
	}()
	<-kd.started

	_, err := runtime.Run(context.Background(), input)
	require.ErrorIs(t, err, ErrSyncAlreadyRunning)

	close(kd.release)
	require.NoError(t, <-done)
	require.EqualValues(t, 1, countRunLogs(t, db))
}

type notReadyKingdeeClient struct{ fakeKingdeeWarehouseClient }

func (notReadyKingdeeClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) {
	return nil, fmt.Errorf("%w: kingdee warehouse list API is not implemented", transport.ErrNotImplemented)
}

func TestRuntimeRunRecordsNotReadyFailure(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	seedDefaultConfig(t, db, integrationModel.SystemTypeKingdee, true)
	seedDefaultConfig(t, db, integrationModel.SystemTypeLingxing, true)
	runtime := NewKingdeeLingxingRuntime(db, staticFactory(&notReadyKingdeeClient{}, &fakeLingxingWarehouseClient{}))

	run, err := runtime.Run(context.Background(), ManualSyncInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, TriggerType: integrationModel.TriggerTypeManual})
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	require.Equal(t, integrationModel.RunStatusFailed, run.Status)
	require.NotEmpty(t, run.RunID)
	require.Contains(t, run.Summary, "not implemented")
}

func TestRuntimeFactoryErrorDoesNotStartRun(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	seedDefaultConfig(t, db, integrationModel.SystemTypeKingdee, true)
	seedDefaultConfig(t, db, integrationModel.SystemTypeLingxing, true)
	runtime := NewKingdeeLingxingRuntime(db, func(kd, lx integrationModel.KingdeeLingxingConfig) (kingdee.Client, lingxing.Client, error) {
		return nil, nil, errors.New("credential decryption failed")
	})

	_, err := runtime.Run(context.Background(), ManualSyncInput{SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing, TriggerType: integrationModel.TriggerTypeManual})
	require.Error(t, err)
	require.Zero(t, countRunLogs(t, db))
}
