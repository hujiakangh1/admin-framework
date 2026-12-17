package integration

import (
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newIntegrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func migrateIntegrationModels(t *testing.T, db *gorm.DB) {
	t.Helper()
	err := db.AutoMigrate(
		&integrationModel.KingdeeLingxingConfig{},
		&integrationModel.KingdeeLingxingMapping{},
		&integrationModel.KingdeeLingxingCursor{},
		&integrationModel.KingdeeLingxingRecord{},
		&integrationModel.KingdeeLingxingRunLog{},
		&integrationModel.KingdeeLingxingSchedule{},
	)
	require.NoError(t, err)
}

func TestIntegrationModelsMigrate(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)

	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingConfig{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingMapping{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingCursor{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingRecord{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingRunLog{}))
}

func TestBuildIdempotencyKey(t *testing.T) {
	require.Equal(t, "lingxing:sales_order:SO-1->kingdee:sales_order", BuildIdempotencyKey("lingxing", "sales_order", "SO-1", "kingdee", "sales_order"))
}

func TestGetOrCreateRecordIsIdempotent(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	first, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.True(t, created)

	second, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.ID, second.ID)
}

func TestGetOrCreateRecordIsScopedByProfile(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	first, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{ProfileID: "profile-a", SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-SAME", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.True(t, created)

	second, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{ProfileID: "profile-b", SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-SAME", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, first.ID, second.ID)
	require.NotEqual(t, first.IdempotencyKey, second.IdempotencyKey)
}

func TestMarkRecordFailedSchedulesRetry(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	record, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-1", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	require.NoError(t, svc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", now))

	var stored integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.First(&stored, record.ID).Error)
	require.Equal(t, integrationModel.SyncStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.NotNil(t, stored.NextRetryAt)
	require.Equal(t, now.Add(5*time.Minute), *stored.NextRetryAt)

	secondFailureAt := now.Add(time.Minute)
	require.NoError(t, svc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, "remote error", "{\"attempt\":2}", secondFailureAt))
	require.NoError(t, db.First(&stored, record.ID).Error)
	require.Equal(t, 2, stored.RetryCount)
	require.NotNil(t, stored.NextRetryAt)
	require.Equal(t, secondFailureAt.Add(15*time.Minute), *stored.NextRetryAt)
}

func TestStartRunCreatesRunningLog(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	run, err := svc.StartRun(integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationModel.TriggerTypeScheduled, now)
	require.NoError(t, err)
	require.NotEmpty(t, run.RunID)
	require.Equal(t, integrationModel.RunStatusRunning, run.Status)
	require.Equal(t, now, run.StartedAt)

	var stored integrationModel.KingdeeLingxingRunLog
	require.NoError(t, db.Where("run_id = ?", run.RunID).First(&stored).Error)
	require.Equal(t, integrationModel.SyncTypeSalesOrderLingxingToKingdee, stored.SyncType)
	require.Equal(t, integrationModel.TriggerTypeScheduled, stored.TriggerType)
}

func TestFinishRunUpdatesCountsAndReturnsNotFound(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	startedAt := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(2 * time.Minute)
	run, err := svc.StartRun(integrationModel.SyncTypeSalesOrderLingxingToKingdee, integrationModel.TriggerTypeManual, startedAt)
	require.NoError(t, err)

	require.NoError(t, svc.FinishRun(run.RunID, 4, 2, 1, 1, "partial", finishedAt))

	var stored integrationModel.KingdeeLingxingRunLog
	require.NoError(t, db.Where("run_id = ?", run.RunID).First(&stored).Error)
	require.Equal(t, integrationModel.RunStatusPartialFailed, stored.Status)
	require.Equal(t, 4, stored.TotalCount)
	require.Equal(t, 2, stored.SuccessCount)
	require.Equal(t, 1, stored.FailedCount)
	require.Equal(t, 1, stored.SkippedCount)
	require.Equal(t, "partial", stored.Summary)
	require.NotNil(t, stored.FinishedAt)
	require.Equal(t, finishedAt, *stored.FinishedAt)

	err = svc.FinishRun("missing-run", 1, 1, 0, 0, "missing", finishedAt)
	require.ErrorIs(t, err, ErrStateNotFound)
}

func TestMarkRecordProcessingClaimsOnlyEligibleRecords(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)
	now := time.Now().UTC()

	pending, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-PENDING", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.NoError(t, svc.MarkRecordProcessing(pending.ID, "run-pending"))
	var storedPending integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.First(&storedPending, pending.ID).Error)
	require.Equal(t, integrationModel.SyncStatusProcessing, storedPending.Status)
	require.Equal(t, "run-pending", storedPending.RunID)

	require.ErrorIs(t, svc.MarkRecordProcessing(pending.ID, "run-again"), ErrStateTransitionConflict)

	successful, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-SUCCESS", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", successful.ID).Update("status", integrationModel.SyncStatusSuccess).Error)
	require.ErrorIs(t, svc.MarkRecordProcessing(successful.ID, "run-success"), ErrStateTransitionConflict)

	notDueRetryAt := now.Add(time.Hour)
	notDue, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-NOT-DUE", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", notDue.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "next_retry_at": notDueRetryAt}).Error)
	require.ErrorIs(t, svc.MarkRecordProcessing(notDue.ID, "run-not-due"), ErrStateTransitionConflict)

	dueRetryAt := now.Add(-time.Minute)
	due, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-DUE", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", due.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusRetrying, "next_retry_at": dueRetryAt}).Error)
	require.NoError(t, svc.MarkRecordProcessing(due.ID, "run-due"))
}

func TestMarkRecordSuccessUpdatesRecordAndReturnsNotFound(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	record, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-SUCCESS", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	nextRetryAt := time.Date(2026, 8, 19, 11, 0, 0, 0, time.UTC)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", record.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "last_error_code": integrationModel.ErrorCodeNetworkError, "last_error_message": "timeout", "next_retry_at": nextRetryAt}).Error)

	require.NoError(t, svc.MarkRecordSuccess(record.ID, "WH-TARGET", "1001"))

	var stored integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.First(&stored, record.ID).Error)
	require.Equal(t, integrationModel.SyncStatusSuccess, stored.Status)
	require.Equal(t, "WH-TARGET", stored.TargetBizNo)
	require.Equal(t, "1001", stored.TargetBizID)
	require.Empty(t, stored.LastErrorCode)
	require.Empty(t, stored.LastErrorMessage)
	require.Nil(t, stored.NextRetryAt)

	err = svc.MarkRecordSuccess(999999, "missing", "missing")
	require.ErrorIs(t, err, ErrStateNotFound)
}

func TestNextRetryAtUsesBackoffLadderAndCap(t *testing.T) {
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)

	require.Equal(t, now.Add(5*time.Minute), NextRetryAt(now, 0))
	require.Equal(t, now.Add(5*time.Minute), NextRetryAt(now, 1))
	require.Equal(t, now.Add(15*time.Minute), NextRetryAt(now, 2))
	require.Equal(t, now.Add(30*time.Minute), NextRetryAt(now, 3))
	require.Equal(t, now.Add(time.Hour), NextRetryAt(now, 4))
	require.Equal(t, now.Add(2*time.Hour), NextRetryAt(now, 5))
	require.Equal(t, now.Add(2*time.Hour), NextRetryAt(now, 6))
}

func TestListDueRetryRecordsFiltersAndOrdersDeterministically(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	dueSameAt := now.Add(-5 * time.Minute)
	dueEarlierAt := now.Add(-10 * time.Minute)
	futureAt := now.Add(time.Minute)

	dueSameA, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-DUE-A", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", dueSameA.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": 1, "next_retry_at": dueSameAt}).Error)

	dueSameB, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-DUE-B", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", dueSameB.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusRetrying, "retry_count": 2, "next_retry_at": dueSameAt}).Error)

	dueEarlier, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-DUE-EARLIER", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", dueEarlier.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": 1, "next_retry_at": dueEarlierAt}).Error)

	future, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-FUTURE", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", future.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": 1, "next_retry_at": futureAt}).Error)

	exhausted, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-EXHAUSTED", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", exhausted.ID).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": 5, "next_retry_at": dueEarlierAt}).Error)

	records, err := svc.ListDueRetryRecords(now, 10)
	require.NoError(t, err)
	require.Len(t, records, 3)
	require.Equal(t, []uint{dueEarlier.ID, dueSameA.ID, dueSameB.ID}, []uint{records[0].ID, records[1].ID, records[2].ID})
}

func TestGetCursorCreatesMissingCursor(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	cursor, err := svc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-1")
	require.NoError(t, err)
	require.NotZero(t, cursor.ID)
	require.Equal(t, integrationModel.SyncTypeSalesOrderLingxingToKingdee, cursor.SyncType)
	require.Equal(t, "profile-1", cursor.ProfileID)
	require.Nil(t, cursor.CursorTime)

	again, err := svc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-1")
	require.NoError(t, err)
	require.Equal(t, cursor.ID, again.ID)
}

func TestAdvanceCursorCreatesAndDoesNotMoveBackwards(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	firstCursorTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	firstSuccessAt := firstCursorTime.Add(time.Minute)
	require.NoError(t, svc.AdvanceCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2", firstCursorTime, firstSuccessAt))

	cursor, err := svc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2")
	require.NoError(t, err)
	require.NotNil(t, cursor.CursorTime)
	require.Equal(t, firstCursorTime, *cursor.CursorTime)
	require.NotNil(t, cursor.LastSuccessAt)
	require.Equal(t, firstSuccessAt, *cursor.LastSuccessAt)

	olderCursorTime := firstCursorTime.Add(-time.Hour)
	secondSuccessAt := firstSuccessAt.Add(time.Hour)
	require.NoError(t, svc.AdvanceCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2", olderCursorTime, secondSuccessAt))

	cursor, err = svc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2")
	require.NoError(t, err)
	require.NotNil(t, cursor.CursorTime)
	require.Equal(t, firstCursorTime, *cursor.CursorTime)
	require.NotNil(t, cursor.LastSuccessAt)
	require.Equal(t, secondSuccessAt, *cursor.LastSuccessAt)

	newerCursorTime := firstCursorTime.Add(time.Hour)
	thirdSuccessAt := secondSuccessAt.Add(time.Hour)
	require.NoError(t, svc.AdvanceCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2", newerCursorTime, thirdSuccessAt))

	cursor, err = svc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "profile-2")
	require.NoError(t, err)
	require.NotNil(t, cursor.CursorTime)
	require.Equal(t, newerCursorTime, *cursor.CursorTime)
	require.NotNil(t, cursor.LastSuccessAt)
	require.Equal(t, thirdSuccessAt, *cursor.LastSuccessAt)
}

// Callers pass local time (UTC+8 on the production Jenkins host). Retry times
// must be stored in UTC so they compare correctly with MarkRecordProcessing's
// UTC clock, including on SQLite where timestamps are compared as text.
func TestRetryTimesAreStoredInUTCRegardlessOfCallerZone(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)
	utc8 := time.FixedZone("UTC+8", 8*60*60)
	record, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-TZ", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)

	failedAt := time.Now().Add(-time.Hour).In(utc8)
	require.NoError(t, svc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", failedAt))
	var stored integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.First(&stored, record.ID).Error)
	require.Equal(t, time.UTC, stored.NextRetryAt.Location())
	require.True(t, stored.NextRetryAt.Equal(failedAt.Add(5*time.Minute)))

	due, err := svc.ListDueRetryRecords(time.Now().In(utc8), 10)
	require.NoError(t, err)
	require.Len(t, due, 1)

	affected, err := svc.MarkRecordsDue([]uint{record.ID}, time.Now().In(utc8))
	require.NoError(t, err)
	require.EqualValues(t, 1, affected)
	require.NoError(t, svc.MarkRecordProcessing(record.ID, "run-tz"))
}
