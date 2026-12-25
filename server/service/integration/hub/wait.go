package hub

import (
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"gorm.io/gorm"
)

const (
	waitingCode = "waiting"
	// waitDelay is how long a waiting task rests before it looks again.
	waitDelay        = 10 * time.Minute
	waitingLongAfter = 24 * time.Hour
)

type waitError struct{ reason string }

func (e *waitError) Error() string { return waitingCode + ": " + e.reason }

// Wait makes a step try again in ten minutes because something else has to
// happen first. It is no failure, so a task may wait forever; the overview
// warns after a day. The reason is stored and shown, so it must not hold source
// data beyond codes.
func Wait(reason string) error { return &waitError{reason: reason} }

// waitingSince is when the task began to wait at its current step. Looks that
// fail or are interrupted do not end the wait.
func (c *claim) waitingSince(end outcome, now time.Time) *time.Time {
	switch {
	case end.status == integrationModel.HubStatusSuccess || end.status == integrationModel.HubStatusManual:
		return nil
	case end.code == waitingCode && c.task.WaitingSince == nil:
		return &now
	default:
		return c.task.WaitingSince
	}
}

// sameWait tells whether the task was already waiting for this reason. Logging
// it every ten minutes would bury the rest of the history.
func (c *claim) sameWait(entry logEntry) bool {
	return entry.result == integrationModel.HubResultWaiting && c.task.LastErrorCode == waitingCode && c.task.LastErrorMessage == limitMessage(entry.message)
}

func waitingAlert(db *gorm.DB, flow string, now time.Time) ([]Alert, error) {
	var count int64
	err := db.Model(&integrationModel.HubTask{}).
		Where("flow = ? AND waiting_since < ?", flow, storedTime(now.Add(-waitingLongAfter))).Count(&count).Error
	if err != nil || count == 0 {
		return nil, err
	}
	return []Alert{{AlertWaitingLong, fmt.Sprintf("%d 个任务等待超过 24 小时", count)}}, nil
}
