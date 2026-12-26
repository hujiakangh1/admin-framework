package hub

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// maxAttempts is how often one step may fail before a person takes over.
const maxAttempts = 5

const stepErrorMessage = "步骤执行出错，详情请查看服务日志"

type runnerLimits struct {
	// step must stay below leaseTime, or a slow step would lose its task.
	step time.Duration
	poll time.Duration
	// batch is how long one round may keep starting tasks of a flow.
	batch time.Duration
	// hold is how long a flow pauses after a connection problem.
	hold time.Duration
}

// Runner polls the flows' sources and runs their tasks.
type Runner struct {
	db          *gorm.DB
	flows       []Flow
	logger      *zap.Logger
	now         func() time.Time
	codec       func() (*integration.SecretCodec, error)
	limits      runnerLimits
	connections *connections

	// invalid is set when the flow list is wrong; then nothing runs.
	invalid bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	// mu also makes sure that no round starts after Stop.
	mu   sync.Mutex
	busy map[string]bool
}

func NewRunner(db *gorm.DB, flows []Flow, logger *zap.Logger) *Runner {
	ctx, cancel := context.WithCancel(context.Background())
	err := validateFlows(flows)
	if err != nil {
		logger.Error("流程清单不正确，流程不会运行", zap.Error(err))
	}
	return &Runner{
		db:          db,
		flows:       flows,
		logger:      logger,
		now:         time.Now,
		codec:       integration.NewRuntimeCodec,
		limits:      runnerLimits{step: 5 * time.Minute, poll: pollTimeout, batch: 10 * time.Minute, hold: 5 * time.Minute},
		connections: &connections{db: db},
		invalid:     err != nil,
		ctx:         ctx,
		cancel:      cancel,
		busy:        map[string]bool{},
	}
}

// Stop interrupts everything that is running, without waiting for it.
func (r *Runner) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel()
}

// Wait returns when nothing is running any more.
func (r *Runner) Wait() { r.wg.Wait() }

// ensureFlow returns the saved state of a flow, creating it switched off.
func ensureFlow(db *gorm.DB, flow Flow) (integrationModel.HubFlow, error) {
	row, found, err := findFlow(db, flow.Name)
	if found || err != nil {
		return row, err
	}
	created := newFlowRow(flow)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&created).Error; err != nil {
		return row, err
	}
	row, found, err = findFlow(db, flow.Name)
	if err == nil && !found {
		err = fmt.Errorf("flow %s could not be saved", flow.Name)
	}
	return row, err
}

func newFlowRow(flow Flow) integrationModel.HubFlow {
	row := integrationModel.HubFlow{Flow: flow.Name}
	if flow.Poll != nil {
		row.IntervalMinutes = flow.intervalMinutes()
	}
	return row
}

func findFlow(db *gorm.DB, name string) (integrationModel.HubFlow, bool, error) {
	var rows []integrationModel.HubFlow
	err := db.Where("flow = ?", name).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return integrationModel.HubFlow{}, false, err
	}
	return rows[0], true, nil
}

// mayRun tells whether the flow is on, not on hold, and the service is not
// shutting down.
func (r *Runner) mayRun(flow Flow) (bool, error) {
	if r.ctx.Err() != nil {
		return false, nil
	}
	row, found, err := findFlow(r.db, flow.Name)
	return found && row.Enabled && !onHold(row, r.now()), err
}

func onHold(row integrationModel.HubFlow, now time.Time) bool {
	return row.HoldUntil != nil && row.HoldUntil.After(now)
}

// hold pauses the whole flow: with a broken connection every task would fail.
func (r *Runner) hold(flow, reason string) error {
	return r.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", flow).Updates(map[string]any{
		"hold_until":  storedTime(r.now().Add(r.limits.hold)),
		"hold_reason": limitMessage(reason),
	}).Error
}

// openQueue puts the flow on hold when the deployment key is unusable.
func (r *Runner) openQueue(flow Flow) (*Queue, bool) {
	codec, err := r.codec()
	if err != nil {
		r.holdFlow(flow, 0, "connection", err.Error())
		return nil, false
	}
	return NewQueue(r.db, codec, r.now), true
}

func (r *Runner) holdFlow(flow Flow, taskID uint, code, reason string) {
	r.logger.Warn("流程已暂停", zap.String("flow", flow.Name), zap.Uint("taskId", taskID), zap.String("code", code))
	if err := r.hold(flow.Name, reason); err != nil {
		r.logger.Error("流程暂停状态保存失败", zap.String("flow", flow.Name), zap.Error(err))
	}
}

// runTasks works through the due tasks of a flow until none is left or the
// round has lasted long enough.
func (r *Runner) runTasks(flow Flow) {
	queue, ok := r.openQueue(flow)
	if !ok {
		return
	}
	for deadline := r.now().Add(r.limits.batch); r.now().Before(deadline); {
		run, err := r.mayRun(flow)
		if err != nil {
			r.logger.Error("流程状态读取失败", zap.String("flow", flow.Name), zap.Error(err))
		}
		if !run || err != nil {
			return
		}
		c, err := queue.claimNext(flow)
		if err != nil {
			r.logger.Error("流程任务领取失败", zap.String("flow", flow.Name), zap.Error(err))
			return
		}
		if c == nil {
			return
		}
		if err := r.runTask(queue, c); err != nil {
			// The lease runs out, so the task is picked up again later.
			r.logger.Error("流程任务状态保存失败", zap.String("flow", flow.Name), zap.Uint("taskId", c.task.ID), zap.Error(err))
			if !errors.Is(err, errLeaseLost) {
				return
			}
		}
	}
}

// runTask runs a claimed task from its current step on. It returns only
// errors of saving the task's state.
func (r *Runner) runTask(queue *Queue, c *claim) error {
	if c.payloadErr != nil {
		return r.fail(queue, c, failure{kind: failureManual, code: "payload_unreadable", message: c.payloadErr.Error()}, 0)
	}
	exec := &Exec{
		BizKey: c.task.BizKey, Version: c.task.SourceVersion,
		payload: c.payload, taskID: c.task.ID, flow: c.flow.Name, db: r.db, connections: r.connections,
	}
	for i := c.flow.stepIndex(c.task.Step); ; i++ {
		run, err := r.mayRun(c.flow)
		if err != nil {
			return err
		}
		if !run {
			return r.release(queue, c, 0, time.Time{})
		}
		if err := queue.renew(c); err != nil {
			return err
		}
		step := c.flow.Steps[i]
		started := time.Now()
		exec.note = ""
		err = r.guard(c.flow.Name, r.limits.step, func(ctx context.Context) error { return step.Run(ctx, exec) })
		took := time.Since(started)
		if err != nil {
			if r.ctx.Err() != nil {
				// The other system may still be saving. Looking right after the
				// restart could find nothing, and save a second document.
				var next time.Time
				if transport.ClassOf(err) == transport.ClassUnknown {
					next = integration.NextRetryAt(r.now(), 1)
				}
				return r.release(queue, c, took, next)
			}
			f := classify(err, stepErrorMessage)
			if f.hidden {
				r.logger.Error("流程步骤出错", zap.String("flow", c.flow.Name), zap.Uint("taskId", c.task.ID), zap.String("step", step.Name), zap.Error(err))
			}
			return r.fail(queue, c, f, took)
		}
		done := logEntry{step: step.Name, result: integrationModel.HubResultSuccess, message: exec.note, took: took}
		if i == len(c.flow.Steps)-1 {
			return queue.finish(c, outcome{status: integrationModel.HubStatusSuccess, step: step.Name}, done)
		}
		if err := queue.advance(c, c.flow.Steps[i+1].Name, done); err != nil {
			return err
		}
	}
}

// guard runs a flow's own code with a time limit and turns a panic into an
// error.
func (r *Runner) guard(flow string, limit time.Duration, run func(context.Context) error) (err error) {
	ctx, cancel := context.WithTimeout(r.ctx, limit)
	defer cancel()
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
			r.logger.Error("流程代码异常退出", zap.String("flow", flow), zap.Stack("stack"))
		}
	}()
	return run(ctx)
}

// release gives back an interrupted task; it continues with the same step and
// the interruption does not count as a failure. A zero next leaves it due.
func (r *Runner) release(queue *Queue, c *claim, took time.Duration, next time.Time) error {
	return queue.finish(c, outcome{
		status: integrationModel.HubStatusPending, step: c.task.Step, attempts: c.task.Attempts,
		nextRunAt: next, code: c.task.LastErrorCode, message: c.task.LastErrorMessage,
	}, logEntry{step: c.task.Step, result: integrationModel.HubResultReleased, took: took})
}

func (r *Runner) fail(queue *Queue, c *claim, f failure, took time.Duration) error {
	end := outcome{step: c.task.Step, attempts: c.task.Attempts, code: f.code, message: f.message}
	entry := logEntry{step: c.task.Step, code: f.code, message: f.message, took: took}
	if f.kind != failureConnection && f.kind != failureWait {
		end.attempts++
	}
	switch {
	case f.kind == failureConnection:
		end.status, entry.result = integrationModel.HubStatusPending, integrationModel.HubResultHeld
		r.holdFlow(c.flow, c.task.ID, f.code, f.message)
	case f.kind == failureWait:
		// The calls before the wait worked, so earlier failures are over.
		end.attempts = 0
		end.status, entry.result = integrationModel.HubStatusRetrying, integrationModel.HubResultWaiting
		end.nextRunAt = r.now().Add(waitDelay)
	case f.kind == failureManual || end.attempts >= maxAttempts:
		end.status, entry.result = integrationModel.HubStatusManual, integrationModel.HubResultManual
		r.logger.Warn("流程任务需要人工处理", zap.String("flow", c.flow.Name), zap.Uint("taskId", c.task.ID), zap.String("code", f.code))
	default:
		end.status, entry.result = integrationModel.HubStatusRetrying, integrationModel.HubResultRetry
		end.nextRunAt = integration.NextRetryAt(r.now(), end.attempts)
	}
	return queue.finish(c, end, entry)
}
