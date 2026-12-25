package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

// interruptedRecord is what a process leaves behind when it dies while
// syncing one document: claimed, never finished.
func (f *schedulerFixture) interruptedRecord(t *testing.T, syncType, source, bizNo, target, targetType string, updatedAt, claimedAt time.Time) integrationModel.KingdeeLingxingRecord {
	t.Helper()
	state := NewKingdeeLingxingStateService(f.db)
	record, _, err := state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: "dead", ProfileID: DefaultProfileID, SyncType: syncType, SourceSystem: source, SourceBizNo: bizNo, SourceUpdatedAt: &updatedAt, TargetSystem: target, TargetBizType: targetType})
	require.NoError(t, err)
	require.NoError(t, state.MarkRecordProcessing(record.ID, "dead"))
	require.NoError(t, f.db.Model(&record).UpdateColumn("updated_at", claimedAt).Error)
	return f.record(t, record.ID)
}

func (f *schedulerFixture) record(t *testing.T, id uint) integrationModel.KingdeeLingxingRecord {
	t.Helper()
	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, f.db.First(&record, id).Error)
	return record
}

// Every automatic plan is off here: the records must not depend on one.
func TestTickReleasesInterruptedRecords(t *testing.T) {
	f := newSchedulerFixture(t)
	now := time.Now()
	add := func(bizNo string, age time.Duration) integrationModel.KingdeeLingxingRecord {
		return f.interruptedRecord(t, integrationModel.SyncTypeMaterialKingdeeToLingxing, integrationModel.SystemTypeKingdee, bizNo, integrationModel.SystemTypeLingxing, integrationModel.TargetBizTypeProductSKU, now, now.Add(-age))
	}
	old, fresh, done := add("M-OLD", 11*time.Minute), add("M-FRESH", 9*time.Minute), add("M-DONE", 0)
	require.NoError(t, NewKingdeeLingxingStateService(f.db).MarkRecordSuccess(done.ID, "SKU", "1"))
	require.NoError(t, f.db.Model(&done).UpdateColumn("updated_at", now.Add(-time.Hour)).Error)

	require.Zero(t, f.tick(now))

	got := f.record(t, old.ID)
	require.Equal(t, integrationModel.SyncStatusFailed, got.Status)
	require.Equal(t, "interrupted", got.LastErrorCode)
	require.Equal(t, "处理中断（如服务重启），等待重新处理", got.LastErrorMessage)
	require.Equal(t, 1, got.RetryCount)
	require.WithinDuration(t, now, *got.NextRetryAt, time.Second)
	require.Equal(t, integrationModel.SyncStatusProcessing, f.record(t, fresh.ID).Status)
	require.Equal(t, integrationModel.SyncStatusSuccess, f.record(t, done.ID).Status)
	require.Equal(t, 1, f.logs.FilterMessage("同步记录处理中断，已改为待重试").Len())

	f.tick(now.Add(time.Second))
	require.Equal(t, 1, f.record(t, old.ID).RetryCount)
	due, err := NewKingdeeLingxingStateService(f.db).ListDueRetryRecords(now.Add(time.Second), 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
}

func TestInterruptedMaterialIsSyncedAgain(t *testing.T) {
	f := newSchedulerFixture(t)
	mapping, state := NewKingdeeLingxingMappingService(f.db), NewKingdeeLingxingStateService(f.db)
	_, err := mapping.SaveMapping(integrationReq.SaveMappingReq{MappingType: "unit", SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "PCS", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "pcs", ProfileID: DefaultProfileID, IsActive: true})
	require.NoError(t, err)
	now := time.Now()
	modified := now.UTC().Truncate(time.Second).Add(-time.Hour)
	record := f.interruptedRecord(t, integrationModel.SyncTypeMaterialKingdeeToLingxing, integrationModel.SystemTypeKingdee, "M-1", integrationModel.SystemTypeLingxing, integrationModel.TargetBizTypeProductSKU, modified, now.Add(-11*time.Minute))
	kd := &fakeKingdeeMaterialClient{materials: []kingdee.Material{{Code: "M-1", Name: "A", BaseUnitCode: "PCS", UpdatedAt: modified}}}
	svc := NewKingdeeLingxingMaterialService(f.db, mapping, state, kd, &fakeLingxingProductClient{})
	options := MaterialSyncOptions{ProfileID: DefaultProfileID, DefaultCategoryCode: "CAT"}

	f.tick(now)
	run, err := svc.RunMaterialSync(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, []int{1, 0}, []int{run.SuccessCount, run.SkippedCount})
	got := f.record(t, record.ID)
	require.Equal(t, integrationModel.SyncStatusSuccess, got.Status)
	require.Empty(t, got.LastErrorCode)
	cursor, err := state.GetCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, DefaultProfileID)
	require.NoError(t, err)
	require.NotNil(t, cursor.CursorTime)
}

// The process may have died after Kingdee saved the order.
func TestInterruptedSalesOrderIsNotCreatedTwice(t *testing.T) {
	f := newSchedulerFixture(t)
	mapping := NewKingdeeLingxingMappingService(f.db)
	seedSalesOrderMappings(t, mapping)
	now := time.Now()
	modified := now.UTC().Truncate(time.Second).Add(-time.Hour)
	record := f.interruptedRecord(t, integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationModel.SystemTypeLingxing, "SO-1", integrationModel.SystemTypeKingdee, integrationModel.TargetBizTypeSalesOrder, modified, now.Add(-11*time.Minute))
	order := lingxing.SalesOrder{OrderNo: "SO-1", UpdatedAt: modified, BillDate: modified, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1}}}
	kd := &fakeKingdeeSalesClient{existing: map[string]kingdee.SalesOrderResult{"SO-1": {BillNo: "KD-9", BillID: "9"}}}
	svc := NewKingdeeLingxingSalesOrderService(f.db, mapping, NewKingdeeLingxingStateService(f.db), &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, kd)

	f.tick(now)
	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{ProfileID: DefaultProfileID})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Empty(t, kd.created)
	got := f.record(t, record.ID)
	require.Equal(t, []string{integrationModel.SyncStatusSuccess, "KD-9"}, []string{got.Status, got.TargetBizNo})
}
