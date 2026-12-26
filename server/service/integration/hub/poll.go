package hub

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// pollOverlap reads the last minutes again, for changes that were saved
	// late in the source. Known changes are dropped by the queue.
	pollOverlap = 5 * time.Minute
	pollTimeout = 10 * time.Minute
	// pollReserve is when a poll is repeated whose process died. Until then it
	// may still be running.
	pollReserve      = pollTimeout + 2*time.Minute
	pollErrorMessage = "拉取出错，详情请查看服务日志"
)

// ErrInvalidFlow marks a request for a flow that does not exist or cannot do
// what was asked. Its text is shown to operators.
var ErrInvalidFlow = errors.New("流程参数错误")

// PollRun is one poll of a flow's source.
type PollRun struct {
	// Since is where to start reading, zero on the first poll.
	Since time.Time

	flow        Flow
	queue       *Queue
	connections *connections
}

// Kingdee returns the client of the default connection.
func (p *PollRun) Kingdee() (*kingdee.HTTPClient, error) { return p.connections.kingdee() }

// Feishu returns the client of the default connection.
func (p *PollRun) Feishu() (*feishu.HTTPClient, error) { return p.connections.feishu() }

// DB is for the flow's own tables. The hub's tables belong to the hub.
func (p *PollRun) DB() *gorm.DB { return p.queue.db }

// Emit saves one page of changes. Everything before cursor must have been
// emitted by then: if the source is not sorted by time, pass a zero cursor
// with every page but the last.
func (p *PollRun) Emit(changes []Change, cursor time.Time) error {
	_, err := p.queue.Enqueue(p.flow, changes, cursor)
	return err
}

// Tick starts a round of every flow that is on, each in its own goroutine, and
// returns how many it started. A flow whose last round is still running is
// skipped.
func (r *Runner) Tick(now time.Time) int {
	if r.invalid || len(r.flows) == 0 {
		return 0
	}
	started := 0
	for _, flow := range r.flows {
		row, err := ensureFlow(r.db, flow)
		if err != nil {
			r.logger.Error("流程状态读取失败", zap.String("flow", flow.Name), zap.Error(err))
			continue
		}
		if row.Enabled && !onHold(row, now) && r.start(flow, now) {
			started++
		}
	}
	if now.Minute() == 0 {
		r.logAlerts(now)
	}
	return started
}

func (r *Runner) start(flow Flow, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.busy[flow.Name] || r.ctx.Err() != nil {
		return false
	}
	r.busy[flow.Name] = true
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			delete(r.busy, flow.Name)
		}()
		if flow.Poll != nil {
			r.poll(flow, now)
		}
		r.runTasks(flow)
	}()
	return true
}

// poll reads the source if it is due.
func (r *Runner) poll(flow Flow, now time.Time) {
	queue, ok := r.openQueue(flow)
	if !ok {
		return
	}
	row, claimed, err := claimPoll(r.db, flow.Name, now)
	if err != nil {
		r.logger.Error("流程状态读取失败", zap.String("flow", flow.Name), zap.Error(err))
	}
	if err != nil || !claimed {
		return
	}
	run := &PollRun{flow: flow, queue: queue, connections: r.connections}
	if row.CursorTime != nil {
		run.Since = row.CursorTime.UTC().Add(-pollOverlap)
	}
	pollErr := r.guard(flow.Name, r.limits.poll, func(ctx context.Context) error { return flow.Poll(ctx, run) })
	finished := storedTime(r.now())
	next := storedTime(integration.NextRunAfter(now, row.IntervalMinutes))
	updates := map[string]any{"last_poll_at": finished}
	switch {
	case pollErr == nil:
		updates["last_poll_status"] = integrationModel.HubPollSuccess
		updates["last_poll_message"] = ""
		updates["failed_polls"] = 0
		updates["poll_ok_at"] = finished
	case r.ctx.Err() != nil:
		// Interrupted by a shutdown: poll again right after the restart.
		updates, next = nil, storedTime(now)
	default:
		f := classify(pollErr, pollErrorMessage)
		if f.hidden {
			r.logger.Error("流程拉取出错", zap.String("flow", flow.Name), zap.Error(pollErr))
		}
		updates["last_poll_status"] = integrationModel.HubPollFailed
		updates["last_poll_message"] = limitMessage(f.message)
		updates["failed_polls"] = gorm.Expr("failed_polls + 1")
		retry := integration.NextRetryAt(finished, row.FailedPolls+1)
		if f.kind == failureConnection {
			r.holdFlow(flow, 0, f.code, f.message)
			retry = finished.Add(r.limits.hold)
		}
		// A flow with a long interval must not wait that long after an outage.
		if retry.Before(next) {
			next = retry
		}
	}
	if err := r.savePoll(row, updates, next); err != nil {
		r.logger.Error("流程拉取结果保存失败", zap.String("flow", flow.Name), zap.Error(err))
	}
}

// savePoll records the result and replaces the reserved time by the next one,
// unless an operator has asked for another time during the poll.
func (r *Runner) savePoll(row integrationModel.HubFlow, updates map[string]any, next time.Time) error {
	if len(updates) > 0 {
		if err := r.db.Model(&integrationModel.HubFlow{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return err
		}
	}
	return r.db.Model(&integrationModel.HubFlow{}).Where("id = ? AND next_poll_at = ?", row.ID, row.NextPollAt).
		Update("next_poll_at", next).Error
}

// claimPoll reserves a due flow by moving its next poll past the longest
// possible one, and returns it with that time. Only the caller whose update
// still sees the time it read may poll.
func claimPoll(db *gorm.DB, name string, now time.Time) (integrationModel.HubFlow, bool, error) {
	row, found, err := findFlow(db, name)
	if err != nil || !found || !row.Enabled || (row.NextPollAt != nil && row.NextPollAt.After(now)) {
		return row, false, err
	}
	query := db.Model(&integrationModel.HubFlow{}).Where("id = ? AND enabled = ?", row.ID, true)
	if row.NextPollAt == nil {
		query = query.Where("next_poll_at IS NULL")
	} else {
		query = query.Where("next_poll_at = ?", row.NextPollAt.UTC())
	}
	reserved := storedTime(now.Add(pollReserve))
	result := query.Update("next_poll_at", reserved)
	row.NextPollAt = &reserved
	return row, result.RowsAffected == 1, result.Error
}

// FlowSettings is what an operator may change.
type FlowSettings struct {
	Flow            string
	Enabled         bool
	IntervalMinutes int
	OperatorID      uint
	WasEnabled      *bool // when set, refuse unless the switch is still like this
}

// UpdateFlow saves the switch and the polling interval. Switching a flow on
// makes it poll within a minute and clears an old pause.
func UpdateFlow(db *gorm.DB, flows []Flow, in FlowSettings, now time.Time) (integrationModel.HubFlow, error) {
	flow, err := flowByName(flows, in.Flow)
	if err != nil {
		return integrationModel.HubFlow{}, err
	}
	if flow.Poll == nil {
		in.IntervalMinutes = 0
	} else if !slices.Contains(integrationModel.ScheduleIntervals, in.IntervalMinutes) {
		return integrationModel.HubFlow{}, fmt.Errorf("%w：频率只能是 %s 分钟", ErrInvalidFlow, intervalList())
	}
	now = storedTime(now)
	var saved integrationModel.HubFlow
	err = db.Transaction(func(tx *gorm.DB) error {
		row, err := ensureFlow(tx, flow)
		if err != nil {
			return err
		}
		// Locked, so that two operators cannot both pass the check below.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, row.ID).Error; err != nil {
			return err
		}
		if in.WasEnabled != nil && *in.WasEnabled != row.Enabled {
			return fmt.Errorf("%w：流程“%s”的开关刚被修改过，请核对后重试", ErrInvalidFlow, flow.Title)
		}
		updates := map[string]any{"enabled": in.Enabled, "interval_minutes": in.IntervalMinutes, "updated_by": in.OperatorID}
		if in.Enabled != row.Enabled {
			// Switching off takes a confirmation back, and an old number means
			// nothing when the flow comes back.
			maps.Copy(updates, removalUpdates(nil))
		}
		if in.Enabled && !row.Enabled {
			updates["next_poll_at"] = now
			updates["poll_ok_at"] = now
			updates["hold_until"] = nil
			updates["hold_reason"] = ""
			updates["failed_polls"] = 0
		} else if in.IntervalMinutes != row.IntervalMinutes && row.NextPollAt != nil {
			if next := integration.NextRunAfter(now, in.IntervalMinutes); next.Before(*row.NextPollAt) {
				updates["next_poll_at"] = next
			}
		}
		if err := tx.Model(&integrationModel.HubFlow{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&saved, row.ID).Error
	})
	return saved, err
}

// RequestPoll makes a flow poll within a minute, even if it is on hold.
func RequestPoll(db *gorm.DB, flows []Flow, name string, now time.Time) error {
	flow, err := flowByName(flows, name)
	if err != nil {
		return err
	}
	if flow.Poll == nil {
		return fmt.Errorf("%w：流程“%s”不需要拉取", ErrInvalidFlow, name)
	}
	row, found, err := findFlow(db, name)
	if err != nil {
		return err
	}
	if !found || !row.Enabled {
		return flowIsOff(flow)
	}
	return db.Model(&integrationModel.HubFlow{}).Where("id = ?", row.ID).
		Updates(map[string]any{"next_poll_at": storedTime(now), "hold_until": nil, "hold_reason": ""}).Error
}

func flowIsOff(flow Flow) error {
	return fmt.Errorf("%w：流程“%s”已关闭，请先开启", ErrInvalidFlow, flow.Name)
}

func flowByName(flows []Flow, name string) (Flow, error) {
	for _, flow := range flows {
		if flow.Name == name {
			return flow, nil
		}
	}
	return Flow{}, fmt.Errorf("%w：流程“%s”不存在", ErrInvalidFlow, name)
}

func intervalList() string {
	parts := make([]string, len(integrationModel.ScheduleIntervals))
	for i, minutes := range integrationModel.ScheduleIntervals {
		parts[i] = strconv.Itoa(minutes)
	}
	return strings.Join(parts, "、")
}
