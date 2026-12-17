package integration

import (
	"errors"
	"fmt"
	"slices"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

// ErrInvalidSchedule wraps every rejected automatic sync plan change.
var ErrInvalidSchedule = errors.New("invalid schedule")

// scheduleMessageLimit is the column size; Truncate adds one rune (…) past its limit.
const scheduleMessageLimit = 255

// UpdateScheduleInput is one change to an automatic sync plan.
type UpdateScheduleInput struct {
	ScheduleType    string
	Enabled         bool
	IntervalMinutes int
	OperatorID      uint
}

// KingdeeLingxingScheduleService stores automatic sync plans and hands out due ones.
type KingdeeLingxingScheduleService struct {
	db *gorm.DB
}

func NewKingdeeLingxingScheduleService(db *gorm.DB) *KingdeeLingxingScheduleService {
	return &KingdeeLingxingScheduleService{db: db}
}

// List returns every plan in display order, creating missing ones disabled.
func (s *KingdeeLingxingScheduleService) List() ([]integrationModel.KingdeeLingxingSchedule, error) {
	list := make([]integrationModel.KingdeeLingxingSchedule, 0, len(integrationModel.ScheduleTypes))
	for _, scheduleType := range integrationModel.ScheduleTypes {
		row, err := s.ensure(s.db, scheduleType)
		if err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, nil
}

func (s *KingdeeLingxingScheduleService) ensure(db *gorm.DB, scheduleType string) (integrationModel.KingdeeLingxingSchedule, error) {
	row := integrationModel.KingdeeLingxingSchedule{}
	err := db.Where(integrationModel.KingdeeLingxingSchedule{ScheduleType: scheduleType}).
		Attrs(integrationModel.KingdeeLingxingSchedule{IntervalMinutes: integrationModel.DefaultScheduleIntervals[scheduleType]}).
		FirstOrCreate(&row).Error
	return row, err
}

// Update switches a plan on or off and sets its frequency. Turning a plan on
// makes it due now; changing the frequency of a running plan never pushes its
// next run later than it already was.
func (s *KingdeeLingxingScheduleService) Update(in UpdateScheduleInput, now time.Time) (integrationModel.KingdeeLingxingSchedule, error) {
	if !slices.Contains(integrationModel.ScheduleTypes, in.ScheduleType) {
		return integrationModel.KingdeeLingxingSchedule{}, fmt.Errorf("%w: unsupported schedule type %q", ErrInvalidSchedule, in.ScheduleType)
	}
	if !slices.Contains(integrationModel.ScheduleIntervals, in.IntervalMinutes) {
		return integrationModel.KingdeeLingxingSchedule{}, fmt.Errorf("%w: intervalMinutes must be one of %v", ErrInvalidSchedule, integrationModel.ScheduleIntervals)
	}
	var row integrationModel.KingdeeLingxingSchedule
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		if row, err = s.ensure(tx, in.ScheduleType); err != nil {
			return err
		}
		var next *time.Time
		switch {
		case !in.Enabled:
		case !row.Enabled || row.NextRunAt == nil:
			next = &now
		default:
			candidate := nextRunAfter(now, in.IntervalMinutes)
			if row.NextRunAt.Before(candidate) {
				candidate = *row.NextRunAt
			}
			next = &candidate
		}
		row.Enabled = in.Enabled
		row.IntervalMinutes = in.IntervalMinutes
		row.NextRunAt = next
		row.UpdatedBy = in.OperatorID
		return tx.Model(&row).Select("enabled", "interval_minutes", "next_run_at", "updated_by").Updates(&row).Error
	})
	return row, err
}

// ClaimDue returns the enabled plans whose next run has come and moves each
// one's next run forward. A plan is claimed only by the caller whose update
// still sees the next run it read, so a doubled tick runs it once.
func (s *KingdeeLingxingScheduleService) ClaimDue(now time.Time) ([]integrationModel.KingdeeLingxingSchedule, error) {
	var due []integrationModel.KingdeeLingxingSchedule
	if err := s.db.Where("enabled = ? AND next_run_at <= ?", true, now).Order("id").Find(&due).Error; err != nil {
		return nil, err
	}
	claimed := make([]integrationModel.KingdeeLingxingSchedule, 0, len(due))
	for _, row := range due {
		next := nextRunAfter(now, row.IntervalMinutes)
		result := s.db.Model(&integrationModel.KingdeeLingxingSchedule{}).
			Where("id = ? AND enabled = ? AND next_run_at = ?", row.ID, true, *row.NextRunAt).
			Update("next_run_at", next)
		if result.Error != nil {
			return claimed, result.Error
		}
		if result.RowsAffected == 1 {
			row.NextRunAt = &next
			claimed = append(claimed, row)
		}
	}
	return claimed, nil
}

// RecordResult stores the outcome of one automatic run and returns the status
// it replaced, so callers can log only when the outcome changes.
func (s *KingdeeLingxingScheduleService) RecordResult(scheduleType, status, message, runID string, at time.Time) (string, error) {
	var previous string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row, err := s.ensure(tx, scheduleType)
		if err != nil {
			return err
		}
		previous = row.LastStatus
		return tx.Model(&row).Updates(map[string]interface{}{
			"last_run_at":  at,
			"last_status":  status,
			"last_message": transport.Truncate(message, scheduleMessageLimit-1),
			"last_run_id":  runID,
		}).Error
	})
	return previous, err
}

// nextRunAfter counts the interval from the start of now's minute. The cron
// tick fires a few milliseconds after the minute, so counting from now itself
// would leave the next run just past the following tick and start it a minute late.
func nextRunAfter(now time.Time, intervalMinutes int) time.Time {
	return now.Truncate(time.Minute).Add(time.Duration(intervalMinutes) * time.Minute)
}
