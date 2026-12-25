package integration

import (
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrStateNotFound           = errors.New("kingdee lingxing state not found")
	ErrStateTransitionConflict = errors.New("kingdee lingxing state transition conflict")
)

type KingdeeLingxingStateService struct {
	db *gorm.DB
}

func NewKingdeeLingxingStateService(db *gorm.DB) *KingdeeLingxingStateService {
	return &KingdeeLingxingStateService{db: db}
}

type GetOrCreateRecordInput struct {
	RunID           string
	ProfileID       string
	SyncType        string
	SourceSystem    string
	SourceBizNo     string
	SourceUpdatedAt *time.Time
	TargetSystem    string
	TargetBizType   string
}

func BuildIdempotencyKey(sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType string) string {
	return fmt.Sprintf("%s:%s:%s->%s:%s", sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType)
}

func BuildProfileScopedIdempotencyKey(profileID, sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType string) string {
	if profileID == "" {
		return BuildIdempotencyKey(sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType)
	}
	return fmt.Sprintf("profile:%s:%s", profileID, BuildIdempotencyKey(sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType))
}

func (s *KingdeeLingxingStateService) StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	run := integrationModel.KingdeeLingxingRunLog{RunID: uuid.NewString(), SyncType: syncType, TriggerType: triggerType, StartedAt: now, Status: integrationModel.RunStatusRunning}
	return run, s.db.Create(&run).Error
}

func (s *KingdeeLingxingStateService) FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error {
	status := integrationModel.RunStatusSuccess
	if failed > 0 && success > 0 {
		status = integrationModel.RunStatusPartialFailed
	}
	if failed > 0 && success == 0 {
		status = integrationModel.RunStatusFailed
	}
	result := s.db.Model(&integrationModel.KingdeeLingxingRunLog{}).Where("run_id = ?", runID).Updates(map[string]interface{}{"finished_at": now, "status": status, "total_count": total, "success_count": success, "failed_count": failed, "skipped_count": skipped, "summary": summary})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrStateNotFound
	}
	return nil
}

func (s *KingdeeLingxingStateService) GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error) {
	key := BuildProfileScopedIdempotencyKey(input.ProfileID, input.SourceSystem, targetSourceBizType(input.TargetBizType), input.SourceBizNo, input.TargetSystem, input.TargetBizType)
	record := integrationModel.KingdeeLingxingRecord{RunID: input.RunID, SyncType: input.SyncType, SourceSystem: input.SourceSystem, SourceBizNo: input.SourceBizNo, SourceUpdatedAt: input.SourceUpdatedAt, TargetSystem: input.TargetSystem, TargetBizType: input.TargetBizType, IdempotencyKey: key, Status: integrationModel.SyncStatusPending}

	result := s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "idempotency_key"}}, DoNothing: true}).Create(&record)
	if result.Error != nil {
		return integrationModel.KingdeeLingxingRecord{}, false, result.Error
	}
	if result.RowsAffected == 1 {
		return record, true, nil
	}

	var existing integrationModel.KingdeeLingxingRecord
	if err := s.db.Where("idempotency_key = ?", key).First(&existing).Error; err != nil {
		return integrationModel.KingdeeLingxingRecord{}, false, err
	}
	return existing, false, nil
}

func targetSourceBizType(targetBizType string) string {
	if targetBizType == integrationModel.TargetBizTypeSalesOrder {
		return "sales_order"
	}
	return targetBizType
}

func (s *KingdeeLingxingStateService) MarkRecordProcessing(id uint, runID string) error {
	now := time.Now().UTC()
	result := s.db.Model(&integrationModel.KingdeeLingxingRecord{}).
		Where("id = ? AND (status = ? OR (status IN ? AND (next_retry_at IS NULL OR next_retry_at <= ?)))", id, integrationModel.SyncStatusPending, []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}, now).
		Updates(map[string]interface{}{"status": integrationModel.SyncStatusProcessing, "run_id": runID})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrStateTransitionConflict
	}
	return nil
}

// sourceTimeTolerance covers the fractional digits a database drops when it
// stores a source system's modify time.
const sourceTimeTolerance = time.Millisecond

// SyncedVersion reports whether record already holds the source document as it
// was at updatedAt.
func SyncedVersion(record integrationModel.KingdeeLingxingRecord, updatedAt time.Time) bool {
	return record.Status == integrationModel.SyncStatusSuccess && record.SourceUpdatedAt != nil && !updatedAt.After(record.SourceUpdatedAt.Add(sourceTimeTolerance))
}

// ClaimRecordVersion claims a record to sync the source document as it was at
// updatedAt. Unlike MarkRecordProcessing it also reopens a successful record,
// with a fresh retry count, so only use it for targets that can be updated in
// place.
func (s *KingdeeLingxingStateService) ClaimRecordVersion(record integrationModel.KingdeeLingxingRecord, runID string, updatedAt time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if record.Status == integrationModel.SyncStatusSuccess {
			result := tx.Model(&integrationModel.KingdeeLingxingRecord{}).
				Where("id = ? AND status = ?", record.ID, integrationModel.SyncStatusSuccess).
				Updates(map[string]interface{}{"status": integrationModel.SyncStatusPending, "retry_count": 0})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return ErrStateTransitionConflict
			}
		}
		if err := NewKingdeeLingxingStateService(tx).MarkRecordProcessing(record.ID, runID); err != nil {
			return err
		}
		return tx.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", record.ID).Update("source_updated_at", updatedAt).Error
	})
}

func (s *KingdeeLingxingStateService) MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error {
	result := s.db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", id).Updates(map[string]interface{}{"status": integrationModel.SyncStatusSuccess, "target_biz_no": targetBizNo, "target_biz_id": targetBizID, "last_error_code": "", "last_error_message": "", "next_retry_at": nil})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrStateNotFound
	}
	return nil
}

func (s *KingdeeLingxingStateService) MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var record integrationModel.KingdeeLingxingRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "retry_count").First(&record, id).Error; err != nil {
			return err
		}

		retryCount := record.RetryCount + 1
		nextRetryAt := NextRetryAt(now.UTC(), retryCount)
		result := tx.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", id).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": gorm.Expr("retry_count + ?", 1), "next_retry_at": nextRetryAt, "last_error_code": errorCode, "last_error_message": errorMessage, "last_payload_snapshot": payloadSnapshot})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrStateNotFound
		}
		return nil
	})
}

// recordClaimTimeout is far longer than syncing one record takes: a few remote
// calls of at most 30 seconds each.
const recordClaimTimeout = 10 * time.Minute

// ReleaseInterruptedRecords fails the records whose process died while syncing
// them, due now, and returns how many. Nothing else ever releases a processing
// record. Syncing one again is safe: orders are looked up in Kingdee first, and
// warehouses and materials are updated in place.
func (s *KingdeeLingxingStateService) ReleaseInterruptedRecords(now time.Time) (int64, error) {
	result := s.db.Model(&integrationModel.KingdeeLingxingRecord{}).
		Where("status = ? AND updated_at <= ?", integrationModel.SyncStatusProcessing, now.Local().Add(-recordClaimTimeout)).
		Updates(map[string]interface{}{
			"status":             integrationModel.SyncStatusFailed,
			"retry_count":        gorm.Expr("retry_count + ?", 1),
			"next_retry_at":      now.UTC(),
			"last_error_code":    integrationModel.ErrorCodeInterrupted,
			"last_error_message": "处理中断（如服务重启），等待重新处理",
		})
	return result.RowsAffected, result.Error
}

// MarkRecordsDue makes failed or retrying records eligible for the next run
// without resetting their retry count.
//
// Retry times are always stored and compared in UTC: callers pass local time,
// while MarkRecordProcessing checks against UTC, and SQLite compares the stored
// timestamps as text, so mixed zones would leave due records unclaimed.
func (s *KingdeeLingxingStateService) MarkRecordsDue(ids []uint, now time.Time) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	result := s.db.Model(&integrationModel.KingdeeLingxingRecord{}).
		Where("id IN ? AND status IN ?", ids, []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}).
		Update("next_retry_at", now.UTC())
	return result.RowsAffected, result.Error
}

func NextRetryAt(now time.Time, retryCount int) time.Time {
	intervals := []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour}
	if retryCount <= 0 {
		return now.Add(intervals[0])
	}
	idx := retryCount - 1
	if idx >= len(intervals) {
		idx = len(intervals) - 1
	}
	return now.Add(intervals[idx])
}

func (s *KingdeeLingxingStateService) ListDueRetryRecords(now time.Time, limit int) ([]integrationModel.KingdeeLingxingRecord, error) {
	var records []integrationModel.KingdeeLingxingRecord
	err := s.db.Where("status IN ? AND retry_count < ? AND next_retry_at <= ?", []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}, 5, now.UTC()).Order("next_retry_at ASC, id ASC").Limit(limit).Find(&records).Error
	return records, err
}

func (s *KingdeeLingxingStateService) GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error) {
	var cursor integrationModel.KingdeeLingxingCursor
	err := s.db.Where("sync_type = ? AND profile_id = ?", syncType, profileID).First(&cursor).Error
	if err == gorm.ErrRecordNotFound {
		cursor = integrationModel.KingdeeLingxingCursor{SyncType: syncType, ProfileID: profileID}
		err = s.db.Create(&cursor).Error
	}
	return cursor, err
}

func (s *KingdeeLingxingStateService) AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error {
	cursor, err := s.GetCursor(syncType, profileID)
	if err != nil {
		return err
	}

	result := s.db.Model(&integrationModel.KingdeeLingxingCursor{}).
		Where("id = ?", cursor.ID).
		Update("last_success_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrStateNotFound
	}

	result = s.db.Model(&integrationModel.KingdeeLingxingCursor{}).
		Where("id = ? AND (cursor_time IS NULL OR cursor_time < ?)", cursor.ID, cursorTime).
		Update("cursor_time", cursorTime)
	return result.Error
}
