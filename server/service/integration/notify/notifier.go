package notify

import (
	"context"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"gorm.io/gorm"
)

const (
	repeatAfter = 24 * time.Hour
	// overAfter is how long a problem must be gone. A flow with a broken
	// connection looks healthy for a moment at each new try.
	overAfter  = 15 * time.Minute
	retryAfter = 5 * time.Minute
)

// report is what one message says, and the states it settles.
type report struct {
	fresh, repeated, recovered []string
	sent, over                 []uint
}

// Check looks for problems and reports what has changed. It is called every
// minute, and does nothing while the channel is off.
func (s *Service) Check(ctx context.Context, flows []hub.Flow, now time.Time) error {
	db := s.db.WithContext(ctx)
	now = now.UTC().Truncate(time.Millisecond) // stored unchanged by every database
	channel, err := load(db)
	if err != nil || !channel.Enabled {
		return err
	}
	// Of several processes, only one checks in the same minute.
	minute := now.Truncate(time.Minute)
	claim := db.Model(&integrationModel.HubAlertChannel{}).
		Where("id = ? AND (checked_at IS NULL OR checked_at < ?)", channel.ID, minute).UpdateColumn("checked_at", minute)
	if claim.Error != nil || claim.RowsAffected == 0 {
		return claim.Error
	}
	checks, err := collect(db, flows, now)
	if err != nil {
		return err
	}
	r, err := compare(db, checks, now)
	if err != nil {
		return err
	}
	text := r.text()
	if text == "" || (channel.NextTryAt != nil && channel.NextTryAt.After(now)) {
		return nil
	}
	if err := s.send(ctx, channel, text, now); err != nil {
		// Nothing is settled, so the next message says it all again.
		saveErr := db.Model(&channel).Updates(map[string]any{"last_error": err.Error(), "last_error_at": now, "next_try_at": now.Add(retryAfter)}).Error
		if saveErr != nil {
			return saveErr
		}
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if len(r.sent) > 0 {
			if err := tx.Model(&integrationModel.HubAlertState{}).Where("id IN ?", r.sent).Update("last_sent_at", now).Error; err != nil {
				return err
			}
		}
		if err := remove(tx, r.over); err != nil {
			return err
		}
		return tx.Model(&channel).Updates(map[string]any{"last_sent_at": now, "last_error": "", "last_error_at": nil, "next_try_at": nil}).Error
	})
}

func remove(db *gorm.DB, ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	return db.Where("id IN ?", ids).Delete(&integrationModel.HubAlertState{}).Error
}

// compare brings the saved states up to date and tells what to report.
func compare(db *gorm.DB, checks []check, now time.Time) (report, error) {
	var r report
	var rows []integrationModel.HubAlertState
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return r, err
	}
	states := map[string]*integrationModel.HubAlertState{}
	for i := range rows {
		states[rows[i].AlertKey] = &rows[i]
	}
	var silent []uint
	for _, c := range checks {
		state := states[c.key]
		delete(states, c.key)
		switch {
		case c.state == stateUnknown:
		case c.state == stateProblem:
			if state == nil {
				state = &integrationModel.HubAlertState{AlertKey: c.key, FirstSeenAt: now}
				if err := db.Create(state).Error; err != nil {
					return r, err
				}
			} else if state.AbsentSince != nil {
				if err := db.Model(state).Update("absent_since", nil).Error; err != nil {
					return r, err
				}
			}
			switch {
			case state.LastSentAt == nil && now.Sub(state.FirstSeenAt) >= c.delay:
				r.fresh, r.sent = append(r.fresh, c.text), append(r.sent, state.ID)
			case state.LastSentAt != nil && now.Sub(*state.LastSentAt) >= repeatAfter:
				r.repeated, r.sent = append(r.repeated, c.text), append(r.sent, state.ID)
			}
		case state == nil:
		case state.AbsentSince == nil:
			if err := db.Model(state).Update("absent_since", now).Error; err != nil {
				return r, err
			}
		case now.Sub(*state.AbsentSince) < overAfter:
		case state.LastSentAt == nil || c.recovered == "":
			silent = append(silent, state.ID)
		default:
			r.recovered, r.over = append(r.recovered, c.recovered), append(r.over, state.ID)
		}
	}
	// The rest belongs to flows and plans that were switched off or removed.
	for _, state := range states {
		silent = append(silent, state.ID)
	}
	return r, remove(db, silent)
}

func (r report) text() string {
	var b strings.Builder
	for _, part := range []struct {
		title string
		lines []string
	}{{"新问题", r.fresh}, {"超过一天仍未处理", r.repeated}, {"已恢复", r.recovered}} {
		if len(part.lines) > 0 {
			b.WriteString("\n\n" + part.title + "：\n• " + strings.Join(part.lines, "\n• "))
		}
	}
	if b.Len() == 0 {
		return ""
	}
	heading := "异常提醒"
	if len(r.fresh)+len(r.repeated) == 0 {
		heading = "恢复通知"
	}
	return messageHeading + heading + b.String()
}
