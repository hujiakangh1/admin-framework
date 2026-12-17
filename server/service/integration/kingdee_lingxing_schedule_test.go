package integration

import (
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

var scheduleTestNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func newScheduleService(t *testing.T) (*KingdeeLingxingScheduleService, *gorm.DB) {
	t.Helper()
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	return NewKingdeeLingxingScheduleService(db), db
}

func scheduleByType(t *testing.T, db *gorm.DB, scheduleType string) integrationModel.KingdeeLingxingSchedule {
	t.Helper()
	var row integrationModel.KingdeeLingxingSchedule
	require.NoError(t, db.Where("schedule_type = ?", scheduleType).First(&row).Error)
	return row
}

func requireSameTime(t *testing.T, want time.Time, got *time.Time) {
	t.Helper()
	require.NotNil(t, got)
	require.True(t, want.Equal(*got), "want %s, got %s", want, *got)
}

func TestListSeedsDisabledDefaults(t *testing.T) {
	svc, _ := newScheduleService(t)

	list, err := svc.List()
	require.NoError(t, err)
	require.Len(t, list, 4)
	wantIntervals := []int{10, 30, 60, 5}
	for i, row := range list {
		require.Equal(t, integrationModel.ScheduleTypes[i], row.ScheduleType)
		require.False(t, row.Enabled)
		require.Nil(t, row.NextRunAt)
		require.Equal(t, wantIntervals[i], row.IntervalMinutes)
	}
	require.Equal(t, integrationModel.ScheduleTypeRetry, list[3].ScheduleType)

	again, err := svc.List()
	require.NoError(t, err)
	require.Len(t, again, 4)
}

func TestUpdateRejectsUnknownTypeAndInterval(t *testing.T) {
	svc, _ := newScheduleService(t)

	_, err := svc.Update(UpdateScheduleInput{ScheduleType: "x", Enabled: true, IntervalMinutes: 10}, scheduleTestNow)
	require.ErrorIs(t, err, ErrInvalidSchedule)

	_, err = svc.Update(UpdateScheduleInput{ScheduleType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, Enabled: true, IntervalMinutes: 15}, scheduleTestNow)
	require.ErrorIs(t, err, ErrInvalidSchedule)
}

func TestUpdateEnableSetsNextRunNow(t *testing.T) {
	svc, _ := newScheduleService(t)

	row, err := svc.Update(UpdateScheduleInput{ScheduleType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, Enabled: true, IntervalMinutes: 30, OperatorID: 7}, scheduleTestNow)
	require.NoError(t, err)
	require.True(t, row.Enabled)
	requireSameTime(t, scheduleTestNow, row.NextRunAt)
	require.Equal(t, uint(7), row.UpdatedBy)
}

func TestUpdateIntervalNeverDelaysNextRun(t *testing.T) {
	svc, db := newScheduleService(t)
	typ := integrationModel.SyncTypeSalesOrderLingxingToKingdee
	_, err := svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: true, IntervalMinutes: 60}, scheduleTestNow)
	require.NoError(t, err)
	later := scheduleTestNow.Add(50 * time.Minute)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingSchedule{}).Where("schedule_type = ?", typ).Update("next_run_at", later).Error)

	row, err := svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: true, IntervalMinutes: 10}, scheduleTestNow)
	require.NoError(t, err)
	requireSameTime(t, scheduleTestNow.Add(10*time.Minute), row.NextRunAt)

	row, err = svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: true, IntervalMinutes: 60}, scheduleTestNow)
	require.NoError(t, err)
	requireSameTime(t, scheduleTestNow.Add(10*time.Minute), row.NextRunAt)
	require.Equal(t, 60, row.IntervalMinutes)
}

func TestUpdateDisableClearsNextRun(t *testing.T) {
	svc, db := newScheduleService(t)
	typ := integrationModel.SyncTypeMaterialKingdeeToLingxing
	_, err := svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: true, IntervalMinutes: 60}, scheduleTestNow)
	require.NoError(t, err)
	_, err = svc.RecordResult(typ, integrationModel.ScheduleStatusSuccess, "", "run-1", scheduleTestNow)
	require.NoError(t, err)

	row, err := svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: false, IntervalMinutes: 60}, scheduleTestNow)
	require.NoError(t, err)
	require.False(t, row.Enabled)
	require.Nil(t, row.NextRunAt)
	require.Nil(t, scheduleByType(t, db, typ).NextRunAt)
	require.Equal(t, integrationModel.ScheduleStatusSuccess, row.LastStatus)
}

func TestClaimDueClaimsEachScheduleOnce(t *testing.T) {
	svc, db := newScheduleService(t)
	for _, in := range []UpdateScheduleInput{
		{ScheduleType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, Enabled: true, IntervalMinutes: 10},
		{ScheduleType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, Enabled: true, IntervalMinutes: 30},
		{ScheduleType: integrationModel.SyncTypeMaterialKingdeeToLingxing, Enabled: true, IntervalMinutes: 60},
	} {
		_, err := svc.Update(in, scheduleTestNow.Add(-time.Minute))
		require.NoError(t, err)
	}
	future := scheduleTestNow.Add(time.Hour)
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingSchedule{}).Where("schedule_type = ?", integrationModel.SyncTypeMaterialKingdeeToLingxing).Update("next_run_at", future).Error)

	claimed, err := svc.ClaimDue(scheduleTestNow)
	require.NoError(t, err)
	require.Len(t, claimed, 2)
	for _, row := range claimed {
		requireSameTime(t, scheduleTestNow.Add(time.Duration(row.IntervalMinutes)*time.Minute), row.NextRunAt)
		requireSameTime(t, scheduleTestNow.Add(time.Duration(row.IntervalMinutes)*time.Minute), scheduleByType(t, db, row.ScheduleType).NextRunAt)
	}

	again, err := svc.ClaimDue(scheduleTestNow)
	require.NoError(t, err)
	require.Empty(t, again)
}

func TestRecordResultReturnsPreviousStatus(t *testing.T) {
	svc, db := newScheduleService(t)
	typ := integrationModel.ScheduleTypeRetry

	previous, err := svc.RecordResult(typ, integrationModel.ScheduleStatusSkippedNotConfigured, "未配置", "", scheduleTestNow)
	require.NoError(t, err)
	require.Equal(t, "", previous)

	previous, err = svc.RecordResult(typ, integrationModel.ScheduleStatusSuccess, strings.Repeat("长", 400), "run-9", scheduleTestNow.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, integrationModel.ScheduleStatusSkippedNotConfigured, previous)

	row := scheduleByType(t, db, typ)
	require.Equal(t, integrationModel.ScheduleStatusSuccess, row.LastStatus)
	require.Equal(t, "run-9", row.LastRunID)
	require.LessOrEqual(t, len([]rune(row.LastMessage)), 255)
	requireSameTime(t, scheduleTestNow.Add(time.Minute), row.LastRunAt)
}

// Cron fires a few milliseconds after the minute; the next run must stay on
// the minute or the following tick finds it not yet due and runs a minute late.
func TestClaimDueKeepsNextRunOnTheMinute(t *testing.T) {
	svc, _ := newScheduleService(t)
	typ := integrationModel.SyncTypeWarehouseKingdeeToLingxing
	_, err := svc.Update(UpdateScheduleInput{ScheduleType: typ, Enabled: true, IntervalMinutes: 10}, scheduleTestNow)
	require.NoError(t, err)

	claimed, err := svc.ClaimDue(scheduleTestNow.Add(12 * time.Millisecond))
	require.NoError(t, err)
	require.Len(t, claimed, 1)
	requireSameTime(t, scheduleTestNow.Add(10*time.Minute), claimed[0].NextRunAt)

	claimed, err = svc.ClaimDue(scheduleTestNow.Add(10*time.Minute + 4*time.Millisecond))
	require.NoError(t, err)
	require.Len(t, claimed, 1)
}
