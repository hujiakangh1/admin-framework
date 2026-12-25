package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type queueFixture struct {
	t     *testing.T
	db    *gorm.DB
	clock *testClock
	queue *Queue
	flow  Flow
}

func newQueueFixture(t *testing.T) *queueFixture {
	f := &queueFixture{t: t, db: newHubTestDB(t), clock: &testClock{now: testStart}, flow: twoSteps("f")}
	f.queue = NewQueue(f.db, testCodec(t, testKey), f.clock.Now)
	return f
}

func (f *queueFixture) enqueue(bizKey string, version int64, payload any) int {
	f.t.Helper()
	n, err := f.queue.Enqueue(f.flow, []Change{{BizKey: bizKey, Version: version, Payload: payload}}, time.Time{})
	require.NoError(f.t, err)
	return n
}

func (f *queueFixture) claim() *claim {
	f.t.Helper()
	c, err := f.queue.claimNext(f.flow)
	require.NoError(f.t, err)
	return c
}

func (f *queueFixture) set(bizKey string, values map[string]any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Model(&integrationModel.HubTask{}).Where("id = ?", loadTask(f.t, f.db, bizKey).ID).Updates(values).Error)
}

func TestValidateFlows(t *testing.T) {
	require.NoError(t, validateFlows(Flows()))
	require.Empty(t, Flows())
	poll := func(context.Context, *PollRun) error { return nil }
	good := twoSteps("a")
	good.Poll, good.Interval = poll, 10*time.Minute
	require.NoError(t, validateFlows([]Flow{good, twoSteps("b")}))

	sameStep, badInterval, noRun := twoSteps("a"), good, twoSteps("a")
	sameStep.Steps[1].Name = "one"
	badInterval.Interval = 7 * time.Minute
	noRun.Steps[0].Run = nil
	for name, flows := range map[string][]Flow{
		"duplicate flow": {twoSteps("a"), twoSteps("a")},
		"duplicate step": {sameStep},
		"no steps":       {{Name: "a", Title: "a"}},
		"interval":       {badInterval},
		"no name":        {twoSteps("")},
		"long name":      {twoSteps(strings.Repeat("a", 65))},
		"no run":         {noRun},
	} {
		require.Error(t, validateFlows(flows), name)
	}
}

func TestEnqueueCreatesTask(t *testing.T) {
	f := newQueueFixture(t)
	require.Equal(t, 1, f.enqueue("E1", 5, map[string]string{"name": "secret-name"}))
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Equal(t, "one", task.Step)
	require.EqualValues(t, 5, task.SourceVersion)
	require.True(t, strings.HasPrefix(task.PayloadEncrypted, "v1:"))
	require.NotContains(t, task.PayloadEncrypted, "secret-name")
	c := f.claim()
	require.NotNil(t, c)
	require.JSONEq(t, `{"name":"secret-name"}`, string(c.payload))
}

func TestLargePayload(t *testing.T) {
	f := newQueueFixture(t)
	large := strings.Repeat("字", 100_000)
	require.Equal(t, 1, f.enqueue("E1", 1, large))
	require.Equal(t, `"`+large+`"`, string(f.claim().payload))
}

func TestEnqueueDropsOlderAndSame(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 5, "a")
	before := loadTask(t, f.db, "E1")
	f.clock.Advance(time.Minute)
	require.Zero(t, f.enqueue("E1", 4, "b"))
	require.Zero(t, f.enqueue("E1", 5, "a"))
	require.Equal(t, before, loadTask(t, f.db, "E1"))
}

func TestEnqueueReplacesNewer(t *testing.T) {
	for _, status := range []string{integrationModel.HubStatusPending, integrationModel.HubStatusRetrying, integrationModel.HubStatusManual, integrationModel.HubStatusSuccess, integrationModel.HubStatusIgnored} {
		for name, change := range map[string]Change{"newer": {"E1", 6, "a"}, "same version, new content": {"E1", 5, "b"}} {
			t.Run(status+" "+name, func(t *testing.T) {
				f := newQueueFixture(t)
				f.enqueue("E1", 5, "a")
				f.set("E1", map[string]any{"status": status, "step": "two", "attempts": 3, "last_error_code": "x", "last_error_message": "y", "manual_since": testStart, "next_run_at": testStart.Add(time.Hour)})
				require.Equal(t, 1, f.enqueue(change.BizKey, change.Version, change.Payload))
				task := loadTask(t, f.db, "E1")
				require.Equal(t, integrationModel.HubStatusPending, task.Status)
				require.Equal(t, "one", task.Step)
				require.Zero(t, task.Attempts)
				require.Empty(t, task.LastErrorCode+task.LastErrorMessage)
				require.Nil(t, task.ManualSince)
				require.Equal(t, change.Version, task.SourceVersion)
				c := f.claim()
				require.NotNil(t, c)
				require.Equal(t, `"`+change.Payload.(string)+`"`, string(c.payload))
			})
		}
	}
}

func TestEnqueueMarksRunningDirty(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 5, "a")
	c := f.claim()
	require.Equal(t, 1, f.enqueue("E1", 6, "b"))
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusRunning, task.Status)
	require.Equal(t, c.token, task.LeaseToken)
	require.True(t, task.Dirty)
	require.EqualValues(t, 6, task.SourceVersion)
	require.Equal(t, `"a"`, string(c.payload))
}

func TestEnqueueKeepsKeysExact(t *testing.T) {
	f := newQueueFixture(t)
	for _, key := range []string{"E1", "e1", "E1 "} {
		require.Equal(t, 1, f.enqueue(key, 1, key))
	}
	var count int64
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&count).Error)
	require.EqualValues(t, 3, count)
}

func TestEnqueueIsAtomic(t *testing.T) {
	f := newQueueFixture(t)
	require.NoError(t, f.db.Create(&integrationModel.HubFlow{Flow: "f", IntervalMinutes: 5}).Error)
	for name, bad := range map[string]Change{
		"empty key": {"", 1, "a"},
		"long key":  {strings.Repeat("键", 129), 1, "a"},
		"payload":   {"E2", 1, func() {}},
	} {
		_, err := f.queue.Enqueue(f.flow, []Change{{"E1", 1, "a"}, bad}, testStart)
		require.Error(t, err, name)
		var count int64
		require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&count).Error)
		require.Zero(t, count, name)
		var flow integrationModel.HubFlow
		require.NoError(t, f.db.First(&flow).Error)
		require.Nil(t, flow.CursorTime, name)
	}
}

// Flows poll at the same minute. On MySQL, locking a key that does not exist
// yet would make their transactions block each other.
func TestFlowsEnqueueAtTheSameTime(t *testing.T) {
	f := newQueueFixture(t)
	run := rand.Text() // rows deleted by an earlier run would add locks on MySQL
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			flow := twoSteps(fmt.Sprintf("flow%d-%s", i, run))
			for page := range 10 {
				changes := make([]Change, 10)
				for j := range changes {
					changes[j] = Change{fmt.Sprintf("E%d", page*5+j), int64(page), "a"} // half new, half known
				}
				if _, err := f.queue.Enqueue(flow, changes, time.Time{}); err != nil {
					errs[i] = err
					return
				}
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	var count int64
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&count).Error)
	require.EqualValues(t, 6*55, count)
}

// A deadlock or a key inserted by someone else in between is over at the next
// attempt, and a failed attempt leaves nothing behind.
func TestEnqueueTriesAgain(t *testing.T) {
	f := newQueueFixture(t)
	failures := 0
	require.NoError(t, f.db.Callback().Create().Before("gorm:create").Register("fail", func(tx *gorm.DB) {
		if failures > 0 {
			failures--
			_ = tx.AddError(errors.New("deadlock"))
		}
	}))
	failures = 2
	require.Equal(t, 1, f.enqueue("E1", 1, "a"))
	failures = 3
	_, err := f.queue.Enqueue(f.flow, []Change{{"E2", 1, "a"}}, time.Time{})
	require.EqualError(t, err, "deadlock")
	require.Zero(t, failures)
}

func TestEnqueueMovesCursorForwardOnly(t *testing.T) {
	f := newQueueFixture(t)
	require.NoError(t, f.db.Create(&integrationModel.HubFlow{Flow: "f", IntervalMinutes: 5}).Error)
	cursor := func() time.Time {
		var flow integrationModel.HubFlow
		require.NoError(t, f.db.First(&flow).Error)
		return flow.CursorTime.UTC()
	}
	for _, step := range []struct{ emit, want time.Time }{
		{testStart.Add(-time.Hour), testStart.Add(-time.Hour)},
		{testStart.Add(-2 * time.Hour), testStart.Add(-time.Hour)},
		{time.Time{}, testStart.Add(-time.Hour)},
		{testStart.Add(time.Hour), testStart}, // never past now
	} {
		_, err := f.queue.Enqueue(f.flow, nil, step.emit)
		require.NoError(t, err)
		require.Equal(t, step.want, cursor())
	}
}

func TestClaimOnce(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	claims, errs := make([]*claim, 10), make([]error, 10)
	var wg sync.WaitGroup
	for i := range claims {
		wg.Add(1)
		go func() {
			defer wg.Done()
			claims[i], errs[i] = f.queue.claimNext(f.flow)
		}()
	}
	wg.Wait()
	won := 0
	for i := range claims {
		require.NoError(t, errs[i])
		if claims[i] != nil {
			won++
		}
	}
	require.Equal(t, 1, won)
}

func TestClaimSkipsNotDue(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("later", 1, "a")
	f.set("later", map[string]any{"status": integrationModel.HubStatusRetrying, "next_run_at": testStart.Add(time.Minute)})
	f.enqueue("running", 1, "a")
	require.Equal(t, "running", f.claim().task.BizKey)
	_, err := f.queue.Enqueue(twoSteps("other"), []Change{{"E1", 1, "a"}}, time.Time{})
	require.NoError(t, err)
	require.Nil(t, f.claim())
	f.clock.Advance(time.Minute)
	require.Equal(t, "later", f.claim().task.BizKey)
	require.Nil(t, f.claim())
}

func TestClaimAfterLeaseExpires(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	require.NoError(t, f.queue.advance(f.claim(), "two", logEntry{step: "one", result: integrationModel.HubResultSuccess}))
	f.clock.Advance(leaseTime)
	require.Nil(t, f.claim())
	f.clock.Advance(time.Second)
	c := f.claim()
	require.NotNil(t, c)
	require.Equal(t, "two", c.task.Step)
}

func TestClaimDirtyRestarts(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	require.NoError(t, f.queue.advance(f.claim(), "two", logEntry{step: "one", result: integrationModel.HubResultSuccess}))
	f.enqueue("E1", 2, "b")
	f.set("E1", map[string]any{"attempts": 2})
	f.clock.Advance(leaseTime + time.Second)
	c := f.claim()
	require.Equal(t, "one", c.task.Step)
	require.Equal(t, `"b"`, string(c.payload))
	task := loadTask(t, f.db, "E1")
	require.Equal(t, "one", task.Step)
	require.False(t, task.Dirty)
	require.Zero(t, task.Attempts)
}

func TestClaimUnknownStepRestarts(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	f.set("E1", map[string]any{"step": "renamed", "attempts": 2})
	c := f.claim()
	require.Equal(t, "one", c.task.Step)
	require.Zero(t, c.task.Attempts)
	require.Equal(t, "one", loadTask(t, f.db, "E1").Step)
}

func TestOldLeaseCannotWrite(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	old := f.claim()
	f.clock.Advance(leaseTime + time.Second)
	require.NotNil(t, f.claim())
	before := loadTask(t, f.db, "E1")
	entry := logEntry{step: "one", result: integrationModel.HubResultSuccess}
	require.ErrorIs(t, f.queue.renew(old), errLeaseLost)
	require.ErrorIs(t, f.queue.advance(old, "two", entry), errLeaseLost)
	require.ErrorIs(t, f.queue.finish(old, outcome{status: integrationModel.HubStatusSuccess, step: "two"}, entry), errLeaseLost)
	require.Equal(t, before, loadTask(t, f.db, "E1"))
	require.Empty(t, loadLogs(t, f.db, before.ID))
}

// MySQL reports zero affected rows when an update changes nothing.
func TestRenewWithoutChange(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	c := f.claim()
	require.NoError(t, f.queue.renew(c))
	require.NoError(t, f.queue.renew(c))
	f.clock.Advance(leaseTime - time.Second)
	require.NoError(t, f.queue.renew(c))
	f.clock.Advance(leaseTime - time.Second)
	require.Nil(t, f.claim())
}

func TestFinishSuccessClearsPayload(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	c := f.claim()
	require.NoError(t, f.queue.finish(c, outcome{status: integrationModel.HubStatusSuccess, step: "two"}, logEntry{step: "two", result: integrationModel.HubResultSuccess, took: 1500 * time.Millisecond}))
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	require.Empty(t, task.PayloadEncrypted+task.LeaseToken)
	require.Nil(t, task.LeaseUntil)
	require.NotEmpty(t, task.PayloadHash)
	logs := loadLogs(t, f.db, task.ID)
	require.Equal(t, []string{"two:success"}, logResults(logs))
	require.EqualValues(t, 1500, logs[0].DurationMs)
	require.EqualValues(t, 1, logs[0].SourceVersion)
	require.Nil(t, f.claim())
	require.Zero(t, f.enqueue("E1", 1, "a"))
}

func TestFinishDirtyRestarts(t *testing.T) {
	for _, status := range []string{integrationModel.HubStatusSuccess, integrationModel.HubStatusRetrying, integrationModel.HubStatusManual, integrationModel.HubStatusPending} {
		t.Run(status, func(t *testing.T) {
			f := newQueueFixture(t)
			f.enqueue("E1", 1, "a")
			c := f.claim()
			f.enqueue("E1", 2, "b")
			require.NoError(t, f.queue.finish(c, outcome{status: status, step: "two", attempts: 4, nextRunAt: testStart.Add(time.Hour), code: "x", message: "y"}, logEntry{step: "two", result: "any"}))
			task := loadTask(t, f.db, "E1")
			require.Equal(t, integrationModel.HubStatusPending, task.Status)
			require.Equal(t, "one", task.Step)
			require.Zero(t, task.Attempts)
			require.False(t, task.Dirty)
			require.Nil(t, task.ManualSince)
			require.Equal(t, []string{"two:restart"}, logResults(loadLogs(t, f.db, task.ID)))
			again := f.claim()
			require.NotNil(t, again)
			require.Equal(t, `"b"`, string(again.payload))
		})
	}
}

func TestUnreadablePayload(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	other := NewQueue(f.db, testCodec(t, strings.Repeat("x", 32)), f.clock.Now)
	c, err := other.claimNext(f.flow)
	require.NoError(t, err)
	require.Error(t, c.payloadErr)
	require.NotContains(t, c.payloadErr.Error(), strings.TrimPrefix(c.task.PayloadEncrypted, "v1:"))
	require.Nil(t, c.payload)
}

func TestWaitingTaskRestartsOnNewData(t *testing.T) {
	f := newQueueFixture(t)
	f.enqueue("E1", 1, "a")
	f.set("E1", map[string]any{"status": integrationModel.HubStatusRetrying, "step": "two", "last_error_code": "waiting", "last_error_message": "A", "waiting_since": f.clock.Now(), "next_run_at": f.clock.Now().Add(10 * time.Minute)})
	require.Equal(t, 1, f.enqueue("E1", 1, "b"))
	task := loadTask(t, f.db, "E1")
	require.Equal(t, []any{integrationModel.HubStatusPending, "one", ""}, []any{task.Status, task.Step, task.LastErrorCode})
	require.Nil(t, task.WaitingSince)
}
