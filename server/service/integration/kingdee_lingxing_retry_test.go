package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRetryServiceCountsMaterialRecords(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	stateSvc := NewKingdeeLingxingStateService(db)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	record, _, err := stateSvc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "MAT-RETRY", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeProductSKU})
	require.NoError(t, err)
	require.NoError(t, stateSvc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", now.Add(-10*time.Minute)))

	svc := NewKingdeeLingxingRetryService(stateSvc, nil, nil, nil)
	summary, err := svc.RunRetrySync(context.Background(), now)
	require.NoError(t, err)
	require.Equal(t, 1, summary.DueCount)
	require.Equal(t, 1, summary.MaterialCount)
}

func newRetryRuntime(t *testing.T, warehouses []kingdee.Warehouse) (*KingdeeLingxingRuntime, *KingdeeLingxingStateService, *gorm.DB) {
	t.Helper()
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	seedDefaultConfig(t, db, integrationModel.SystemTypeKingdee, true)
	seedDefaultConfig(t, db, integrationModel.SystemTypeLingxing, true)
	_, err := NewKingdeeLingxingMappingService(db).SaveMapping(integrationReq.SaveMappingReq{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "KD-ORG", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "LX-ORG", ProfileID: DefaultProfileID, IsActive: true})
	require.NoError(t, err)
	runtime := NewKingdeeLingxingRuntime(db, staticFactory(&fakeKingdeeWarehouseClient{warehouses: warehouses}, &fakeLingxingWarehouseClient{}))
	return runtime, NewKingdeeLingxingStateService(db), db
}

func seedFailedWarehouseRecord(t *testing.T, state *KingdeeLingxingStateService, runID, code, status string) integrationModel.KingdeeLingxingRecord {
	t.Helper()
	record, _, err := state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: runID, ProfileID: DefaultProfileID, SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: code, TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	if status == integrationModel.SyncStatusFailed {
		// Back-off places the next attempt in the future.
		require.NoError(t, state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, "boom", "", time.Now()))
	} else {
		require.NoError(t, state.db.Model(&record).Update("status", status).Error)
	}
	require.NoError(t, state.db.First(&record, record.ID).Error)
	return record
}

func warehouse(code string) kingdee.Warehouse {
	return kingdee.Warehouse{Code: code, Name: code, OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: time.Now().UTC()}
}

func TestRetryByRecordMarksDueAndRunsItsType(t *testing.T) {
	runtime, state, db := newRetryRuntime(t, []kingdee.Warehouse{warehouse("WH-A")})
	record := seedFailedWarehouseRecord(t, state, "run-1", "WH-A", integrationModel.SyncStatusFailed)

	runs, err := runtime.Retry(context.Background(), integrationReq.RetrySyncReq{RecordID: record.ID}, time.Now())
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, integrationModel.TriggerTypeRetry, runs[0].TriggerType)
	require.Equal(t, integrationModel.SyncTypeWarehouseKingdeeToLingxing, runs[0].SyncType)

	require.NoError(t, db.First(&record, record.ID).Error)
	require.Equal(t, integrationModel.SyncStatusSuccess, record.Status)
	require.Equal(t, 1, record.RetryCount)
}

func TestRetryRejectsSuccessfulRecord(t *testing.T) {
	runtime, state, db := newRetryRuntime(t, nil)
	record := seedFailedWarehouseRecord(t, state, "run-1", "WH-OK", integrationModel.SyncStatusSuccess)

	_, err := runtime.Retry(context.Background(), integrationReq.RetrySyncReq{RecordID: record.ID}, time.Now())
	require.ErrorIs(t, err, ErrNothingToRetry)
	require.Zero(t, countRunLogs(t, db))

	_, err = runtime.Retry(context.Background(), integrationReq.RetrySyncReq{RecordID: 9999}, time.Now())
	require.ErrorIs(t, err, ErrStateNotFound)
}

func TestRetryByRunIDOnlyTouchesFailedRecords(t *testing.T) {
	runtime, state, db := newRetryRuntime(t, nil)
	failed := seedFailedWarehouseRecord(t, state, "run-1", "WH-A", integrationModel.SyncStatusFailed)
	other := seedFailedWarehouseRecord(t, state, "run-2", "WH-B", integrationModel.SyncStatusFailed)
	now := time.Now()

	runs, err := runtime.Retry(context.Background(), integrationReq.RetrySyncReq{RunID: "run-1"}, now)
	require.NoError(t, err)
	require.Len(t, runs, 1)

	require.NoError(t, db.First(&failed, failed.ID).Error)
	require.NoError(t, db.First(&other, other.ID).Error)
	require.False(t, failed.NextRetryAt.After(now))
	require.True(t, other.NextRetryAt.After(now))

	_, err = runtime.Retry(context.Background(), integrationReq.RetrySyncReq{RunID: "run-missing"}, now)
	require.ErrorIs(t, err, ErrNothingToRetry)
}

func TestRetryWithoutTargetRunsTypesWithDueRecords(t *testing.T) {
	runtime, state, db := newRetryRuntime(t, nil)
	_, err := runtime.Retry(context.Background(), integrationReq.RetrySyncReq{}, time.Now())
	require.ErrorIs(t, err, ErrNothingToRetry)

	seedFailedWarehouseRecord(t, state, "run-1", "WH-A", integrationModel.SyncStatusFailed)
	runs, err := runtime.Retry(context.Background(), integrationReq.RetrySyncReq{}, time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, integrationModel.SyncTypeWarehouseKingdeeToLingxing, runs[0].SyncType)
	require.EqualValues(t, 1, countRunLogs(t, db))
}
