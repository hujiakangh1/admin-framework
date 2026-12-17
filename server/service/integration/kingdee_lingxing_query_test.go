package integration

import (
	"testing"
	"time"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

func TestNormalizePage(t *testing.T) {
	page, size := NormalizePage(0, 0)
	require.Equal(t, 1, page)
	require.Equal(t, 10, size)
	page, size = NormalizePage(3, 500)
	require.Equal(t, 3, page)
	require.Equal(t, 100, size)
}

func TestListRecordsFiltersAndOrdersDesc(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	state := NewKingdeeLingxingStateService(db)
	a := seedFailedWarehouseRecord(t, state, "run-1", "WH-ALPHA", integrationModel.SyncStatusFailed)
	b := seedFailedWarehouseRecord(t, state, "run-1", "WH-BETA", integrationModel.SyncStatusFailed)
	seedFailedWarehouseRecord(t, state, "run-2", "WH-GAMMA", integrationModel.SyncStatusSuccess)
	svc := NewKingdeeLingxingQueryService(db)

	list, total, err := svc.ListRecords(integrationReq.SyncRecordListReq{Status: integrationModel.SyncStatusFailed, RunID: "run-1"})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, []uint{b.ID, a.ID}, []uint{list[0].ID, list[1].ID})

	list, total, err = svc.ListRecords(integrationReq.SyncRecordListReq{SourceBizNo: "alp"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "WH-ALPHA", list[0].SourceBizNo)

	_, total, err = svc.ListRecords(integrationReq.SyncRecordListReq{SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing})
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestListRunLogsFiltersAndPaginates(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	state := NewKingdeeLingxingStateService(db)
	now := time.Now()
	for i := 0; i < 3; i++ {
		_, err := state.StartRun(integrationModel.SyncTypeWarehouseKingdeeToLingxing, integrationModel.TriggerTypeManual, now)
		require.NoError(t, err)
	}
	_, err := state.StartRun(integrationModel.SyncTypeMaterialKingdeeToLingxing, integrationModel.TriggerTypeRetry, now)
	require.NoError(t, err)
	svc := NewKingdeeLingxingQueryService(db)

	list, total, err := svc.ListRunLogs(integrationReq.SyncLogListReq{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, PageInfo: commonReq.PageInfo{Page: 2, PageSize: 2}})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, list, 1)

	list, total, err = svc.ListRunLogs(integrationReq.SyncLogListReq{TriggerType: integrationModel.TriggerTypeRetry})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, integrationModel.SyncTypeMaterialKingdeeToLingxing, list[0].SyncType)
}

func TestGetRecord(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	record := seedFailedWarehouseRecord(t, NewKingdeeLingxingStateService(db), "run-1", "WH-A", integrationModel.SyncStatusFailed)
	svc := NewKingdeeLingxingQueryService(db)

	found, err := svc.GetRecord(record.ID)
	require.NoError(t, err)
	require.Equal(t, "boom", found.LastErrorMessage)

	_, err = svc.GetRecord(9999)
	require.ErrorIs(t, err, ErrStateNotFound)
}
