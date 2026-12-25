package integration

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// scheduledRunTimeout bounds one automatic run so a hung remote call cannot
// hold its sync type's lock forever.
const scheduledRunTimeout = 30 * time.Minute

// ScheduleRunner runs syncs for the scheduler; *KingdeeLingxingRuntime satisfies it.
type ScheduleRunner interface {
	Run(ctx context.Context, in ManualSyncInput) (integrationModel.KingdeeLingxingRunLog, error)
	Retry(ctx context.Context, req integrationReq.RetrySyncReq, now time.Time) ([]integrationModel.KingdeeLingxingRunLog, error)
}

// KingdeeLingxingScheduler dispatches due automatic sync plans, each in its own goroutine.
type KingdeeLingxingScheduler struct {
	schedules *KingdeeLingxingScheduleService
	state     *KingdeeLingxingStateService
	provider  func() (ScheduleRunner, error)
	logger    *zap.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	stopped bool
}

func NewKingdeeLingxingScheduler(db *gorm.DB, provider func() (ScheduleRunner, error), logger *zap.Logger) *KingdeeLingxingScheduler {
	if logger == nil {
		logger = zap.NewNop()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &KingdeeLingxingScheduler{
		schedules: NewKingdeeLingxingScheduleService(db),
		state:     NewKingdeeLingxingStateService(db),
		provider:  provider,
		logger:    logger,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// Tick releases interrupted records, then claims the plans due at now and
// starts them. It returns how many it started.
func (s *KingdeeLingxingScheduler) Tick(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return 0
	}
	claimed, err := s.schedules.ClaimDue(now)
	if err != nil {
		s.logger.Error("自动同步计划读取失败", zap.Error(err))
	} else {
		s.releaseInterrupted(now)
	}
	for _, row := range claimed {
		s.wg.Add(1)
		go s.dispatch(row.ScheduleType, now)
	}
	return len(claimed)
}

// releaseInterrupted runs on every tick, even with every plan off, so that the
// sync center can show and retry the records.
func (s *KingdeeLingxingScheduler) releaseInterrupted(now time.Time) {
	released, err := s.state.ReleaseInterruptedRecords(now)
	if err != nil {
		s.logger.Error("中断的同步记录恢复失败", zap.Error(err))
	} else if released > 0 {
		s.logger.Warn("同步记录处理中断，已改为待重试", zap.Int64("count", released))
	}
}

// Wait blocks until every started run has finished and recorded its result.
func (s *KingdeeLingxingScheduler) Wait() { s.wg.Wait() }

// Stop cancels running syncs and refuses further ticks. It does not wait.
func (s *KingdeeLingxingScheduler) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.cancel()
}

func (s *KingdeeLingxingScheduler) dispatch(scheduleType string, now time.Time) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("自动同步运行异常", zap.String("scheduleType", scheduleType), zap.Any("panic", r))
			s.record(scheduleType, scheduleOutcome{status: integrationModel.ScheduleStatusFailed, message: "自动同步运行异常，详情请查看服务日志"}, now)
		}
	}()
	s.record(scheduleType, s.execute(scheduleType, now), now)
}

type scheduleOutcome struct {
	status  string
	message string
	runID   string
}

func (s *KingdeeLingxingScheduler) execute(scheduleType string, now time.Time) scheduleOutcome {
	runner, err := s.provider()
	if err != nil {
		return scheduleOutcome{status: integrationModel.ScheduleStatusSkippedNotConfigured, message: "未运行：" + err.Error()}
	}
	ctx, cancel := context.WithTimeout(s.ctx, scheduledRunTimeout)
	defer cancel()
	if scheduleType == integrationModel.ScheduleTypeRetry {
		runs, err := runner.Retry(ctx, integrationReq.RetrySyncReq{}, now)
		return retryOutcome(runs, err)
	}
	run, err := runner.Run(ctx, ManualSyncInput{SyncType: scheduleType, TriggerType: integrationModel.TriggerTypeScheduled})
	if outcome, ok := skippedOutcome(err); ok {
		return outcome
	}
	if err != nil {
		return scheduleOutcome{status: integrationModel.ScheduleStatusFailed, message: SyncErrorMessage(err), runID: run.RunID}
	}
	return scheduleOutcome{status: runStatusToSchedule(run.Status), message: runCounts(run), runID: run.RunID}
}

func skippedOutcome(err error) (scheduleOutcome, bool) {
	switch {
	case errors.Is(err, ErrRuntimeNotConfigured):
		return scheduleOutcome{status: integrationModel.ScheduleStatusSkippedNotConfigured, message: SyncErrorMessage(err)}, true
	case errors.Is(err, ErrSyncAlreadyRunning):
		return scheduleOutcome{status: integrationModel.ScheduleStatusSkippedRunning, message: SyncErrorMessage(err)}, true
	case errors.Is(err, ErrNothingToRetry):
		return scheduleOutcome{status: integrationModel.ScheduleStatusNothingToRetry}, true
	}
	return scheduleOutcome{}, false
}

func retryOutcome(runs []integrationModel.KingdeeLingxingRunLog, err error) scheduleOutcome {
	if len(runs) == 0 {
		if outcome, ok := skippedOutcome(err); ok {
			return outcome
		}
		return scheduleOutcome{status: integrationModel.ScheduleStatusFailed, message: SyncErrorMessage(err)}
	}
	outcome := scheduleOutcome{status: integrationModel.ScheduleStatusSuccess, message: fmt.Sprintf("重试 %d 批", len(runs))}
	if len(runs) == 1 {
		outcome.runID = runs[0].RunID
	}
	for _, run := range runs {
		outcome.status = worseScheduleStatus(outcome.status, runStatusToSchedule(run.Status))
	}
	if err != nil {
		outcome.status = integrationModel.ScheduleStatusFailed
		outcome.message += "；" + SyncErrorMessage(err)
	}
	return outcome
}

func runStatusToSchedule(status string) string {
	switch status {
	case integrationModel.RunStatusSuccess:
		return integrationModel.ScheduleStatusSuccess
	case integrationModel.RunStatusPartialFailed:
		return integrationModel.ScheduleStatusPartial
	default:
		return integrationModel.ScheduleStatusFailed
	}
}

func worseScheduleStatus(a, b string) string {
	rank := map[string]int{
		integrationModel.ScheduleStatusSuccess: 0,
		integrationModel.ScheduleStatusPartial: 1,
		integrationModel.ScheduleStatusFailed:  2,
	}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func runCounts(run integrationModel.KingdeeLingxingRunLog) string {
	return fmt.Sprintf("共 %d 条，成功 %d，失败 %d，跳过 %d", run.TotalCount, run.SuccessCount, run.FailedCount, run.SkippedCount)
}

func (s *KingdeeLingxingScheduler) record(scheduleType string, outcome scheduleOutcome, now time.Time) {
	previous, err := s.schedules.RecordResult(scheduleType, outcome.status, outcome.message, outcome.runID, now)
	if err != nil {
		s.logger.Error("自动同步结果保存失败", zap.String("scheduleType", scheduleType), zap.Error(err))
		return
	}
	switch outcome.status {
	case integrationModel.ScheduleStatusSkippedNotConfigured:
		if previous != outcome.status {
			s.logger.Warn("自动同步未运行：连接未配置", zap.String("scheduleType", scheduleType), zap.String("reason", outcome.message))
		}
	case integrationModel.ScheduleStatusFailed:
		s.logger.Warn("自动同步运行失败", zap.String("scheduleType", scheduleType), zap.String("runId", outcome.runID), zap.String("reason", outcome.message))
	}
}
