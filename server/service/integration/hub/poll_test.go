package hub

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func polling(name string, poll PollFunc) Flow {
	flow := flowOf(name, okStep)
	flow.Interval, flow.Poll = 5*time.Minute, poll
	return flow
}

// tick runs one round and waits for it.
func (f *runnerFixture) tick() int {
	f.t.Helper()
	n := f.runner.Tick(f.clock.Now())
	f.runner.Wait()
	return n
}

func TestTickWithoutFlows(t *testing.T) {
	db := newHubTestDB(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	require.Zero(t, NewRunner(db, nil, zap.NewNop()).Tick(testStart))
}

func TestTickRefusesInvalidFlows(t *testing.T) {
	f := newRunnerFixture(t)
	r := NewRunner(f.db, []Flow{{Name: "bad"}}, f.runner.logger)
	require.Zero(t, r.Tick(testStart))
	require.Equal(t, 1, f.logs.FilterMessage("流程清单不正确，流程不会运行").Len())
}

func TestTickCreatesFlowsDisabled(t *testing.T) {
	flow := polling("f", func(context.Context, *PollRun) error { t.Error("polled"); return nil })
	f := newRunnerFixture(t, flow)
	require.NoError(t, f.db.Where("1 = 1").Delete(&integrationModel.HubFlow{}).Error)
	require.Zero(t, f.tick())
	row := f.loadFlow("f")
	require.False(t, row.Enabled)
	require.Equal(t, 5, row.IntervalMinutes)
	f.enqueue(flow, "E1", 1, "a")
	require.Zero(t, f.tick())
	require.Equal(t, integrationModel.HubStatusPending, loadTask(t, f.db, "E1").Status)
}

func TestPollThenRun(t *testing.T) {
	flow := polling("f", func(_ context.Context, p *PollRun) error {
		require.True(t, p.Since.IsZero())
		return p.Emit([]Change{{"E1", 1, "a"}}, testStart)
	})
	f := newRunnerFixture(t, flow)
	f.clock.Advance(42 * time.Second)
	require.Equal(t, 1, f.tick())
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E1").Status)
	row := f.loadFlow("f")
	require.Equal(t, testStart.Add(5*time.Minute), row.NextPollAt.UTC())
	require.Equal(t, testStart, row.CursorTime.UTC())
	require.Equal(t, integrationModel.HubPollSuccess, row.LastPollStatus)
	require.Equal(t, f.clock.Now(), row.PollOKAt.UTC())
}

func TestPollStartsFiveMinutesEarly(t *testing.T) {
	var since []time.Time
	flow := polling("f", func(_ context.Context, p *PollRun) error {
		since = append(since, p.Since)
		return p.Emit([]Change{{"E1", 1, "a"}}, testStart)
	})
	f := newRunnerFixture(t, flow)
	f.tick()
	f.clock.Advance(5 * time.Minute)
	f.tick()
	require.Equal(t, []time.Time{{}, testStart.Add(-5 * time.Minute)}, since)
	require.Len(t, loadLogs(t, f.db, loadTask(t, f.db, "E1").ID), 1)
}

func TestPollFailureKeepsCursor(t *testing.T) {
	fail := true
	flow := polling("f", func(_ context.Context, p *PollRun) error {
		if err := p.Emit([]Change{{"E1", 1, "a"}}, testStart.Add(-time.Hour)); err != nil {
			return err
		}
		if fail {
			return classified(transport.ClassTransient, 0, "network_error: page 2")
		}
		return p.Emit(nil, testStart)
	})
	f := newRunnerFixture(t, flow)
	f.tick()
	row := f.loadFlow("f")
	require.Equal(t, testStart.Add(-time.Hour), row.CursorTime.UTC())
	require.Equal(t, 1, row.FailedPolls)
	require.Equal(t, []string{integrationModel.HubPollFailed, "network_error: page 2"}, []string{row.LastPollStatus, row.LastPollMessage})
	require.Nil(t, row.PollOKAt)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E1").Status, "saved tasks still run")
	fail = false
	f.clock.Advance(5 * time.Minute)
	f.tick()
	row = f.loadFlow("f")
	require.Zero(t, row.FailedPolls)
	require.Empty(t, row.LastPollMessage)
	require.Equal(t, f.clock.Now(), row.PollOKAt.UTC())
	require.Equal(t, testStart, row.CursorTime.UTC())
}

func TestCursorNeverInFuture(t *testing.T) {
	flow := polling("f", func(_ context.Context, p *PollRun) error { return p.Emit(nil, testStart.Add(time.Hour)) })
	f := newRunnerFixture(t, flow)
	f.tick()
	require.Equal(t, testStart, f.loadFlow("f").CursorTime.UTC())
}

func TestPollConnectionErrorHolds(t *testing.T) {
	polls := 0
	flow := polling("f", func(context.Context, *PollRun) error {
		polls++
		return classified(transport.ClassConnection, 0, "auth_failed: x")
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.tick()
	row := f.loadFlow("f")
	require.Equal(t, testStart.Add(5*time.Minute), row.HoldUntil.UTC())
	require.Equal(t, 1, row.FailedPolls)
	f.setFlow("f", map[string]any{"next_poll_at": testStart})
	f.clock.Advance(4 * time.Minute)
	require.Zero(t, f.tick())
	require.Equal(t, 1, polls)
	require.Equal(t, integrationModel.HubStatusPending, loadTask(t, f.db, "E1").Status)
	f.clock.Advance(time.Minute)
	require.Equal(t, 1, f.tick())
	require.Equal(t, 2, polls)
}

func TestPollErrorTextStaysPrivate(t *testing.T) {
	for name, poll := range map[string]PollFunc{
		"error": func(context.Context, *PollRun) error { return errors.New("bad secret-payload") },
		"panic": func(context.Context, *PollRun) error { panic("bad secret-payload") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newRunnerFixture(t, polling("f", poll))
			f.tick()
			row := f.loadFlow("f")
			require.Equal(t, "拉取出错，详情请查看服务日志", row.LastPollMessage)
			require.Equal(t, 1, row.FailedPolls)
			require.Equal(t, 1, f.logs.FilterMessage("流程拉取出错").Len())
		})
	}
}

func TestPollWrappedErrorStaysPrivate(t *testing.T) {
	f := newRunnerFixture(t, polling("f", func(context.Context, *PollRun) error {
		return errors.Join(errors.New("sql: secret-payload"), classified(transport.ClassConnection, 0, "auth_failed: x"))
	}))
	f.tick()
	row := f.loadFlow("f")
	require.Equal(t, []string{"auth_failed: x", "auth_failed: x"}, []string{row.LastPollMessage, row.HoldReason})
	require.Equal(t, 1, f.logs.FilterMessage("流程拉取出错").Len())
}

func daily(poll PollFunc) Flow {
	flow := polling("f", poll)
	flow.Interval = 24 * time.Hour
	return flow
}

// A short outage must not cost a daily flow a whole day.
func TestFailedPollIsRepeatedSoon(t *testing.T) {
	for class, waits := range map[transport.Class][]int{
		transport.ClassTransient:  {5, 15, 30, 60},
		transport.ClassConnection: {5, 5, 5},
	} {
		t.Run(string(class), func(t *testing.T) {
			var err error
			f := newRunnerFixture(t, daily(func(context.Context, *PollRun) error { return err }))
			err = classified(class, 0, "x")
			for i, minutes := range waits {
				f.tick()
				row := f.loadFlow("f")
				require.Equal(t, i+1, row.FailedPolls)
				require.Equal(t, f.clock.Now().Add(time.Duration(minutes)*time.Minute), row.NextPollAt.UTC())
				f.clock.Advance(time.Duration(minutes) * time.Minute)
			}
			err = nil
			f.tick()
			row := f.loadFlow("f")
			require.Zero(t, row.FailedPolls)
			require.Equal(t, f.clock.Now().Add(24*time.Hour), row.NextPollAt.UTC())
		})
	}
}

func TestFailedPollKeepsShortInterval(t *testing.T) {
	f := newRunnerFixture(t, polling("f", func(context.Context, *PollRun) error { return classified(transport.ClassTransient, 0, "x") }))
	for range 3 {
		f.tick()
		require.Equal(t, f.clock.Now().Add(5*time.Minute), f.loadFlow("f").NextPollAt.UTC())
		f.clock.Advance(5 * time.Minute)
	}
}

func TestKilledPollIsRepeatedSoon(t *testing.T) {
	polls := 0
	f := newRunnerFixture(t, daily(func(context.Context, *PollRun) error { polls++; return nil }))
	_, claimed, err := claimPoll(f.db, "f", f.clock.Now()) // the process dies here
	require.NoError(t, err)
	require.True(t, claimed)
	f.clock.Advance(f.runner.limits.poll)
	f.tick()
	require.Zero(t, polls, "it could still be running")
	f.clock.Advance(5 * time.Minute)
	f.tick()
	require.Equal(t, 1, polls)
}

func TestRequestDuringPollIsKept(t *testing.T) {
	var f *runnerFixture
	var flow Flow
	polls := 0
	flow = daily(func(context.Context, *PollRun) error {
		if polls++; polls == 1 {
			f.clock.Advance(time.Minute)
			return RequestPoll(f.db, []Flow{flow}, "f", f.clock.Now())
		}
		return nil
	})
	f = newRunnerFixture(t, flow)
	f.tick()
	f.tick()
	require.Equal(t, 2, polls)
}

func TestMissingKeyHoldsFlow(t *testing.T) {
	flow := polling("f", func(context.Context, *PollRun) error { t.Error("polled"); return nil })
	f := newRunnerFixture(t, flow)
	t.Setenv("INTEGRATION_SECRET_KEY", "")
	f.tick()
	row := f.loadFlow("f")
	require.NotNil(t, row.HoldUntil)
	require.Contains(t, row.HoldReason, "INTEGRATION_SECRET_KEY")
}

func TestTickSkipsBusyFlow(t *testing.T) {
	started, release := make(chan struct{}, 1), make(chan struct{})
	slow := polling("slow", func(context.Context, *PollRun) error { started <- struct{}{}; <-release; return nil })
	other := polling("other", func(_ context.Context, p *PollRun) error { return nil })
	f := newRunnerFixture(t, slow, other)
	f.setFlow("other", map[string]any{"enabled": false})
	require.Equal(t, 1, f.runner.Tick(f.clock.Now()))
	<-started
	f.setFlow("other", map[string]any{"enabled": true})
	require.Equal(t, 1, f.runner.Tick(f.clock.Now()))
	close(release)
	f.runner.Wait()
	require.Equal(t, integrationModel.HubPollSuccess, f.loadFlow("other").LastPollStatus)
	require.Equal(t, 2, f.tick())
}

func TestStopDuringPoll(t *testing.T) {
	started := make(chan struct{})
	flow := polling("f", func(ctx context.Context, _ *PollRun) error {
		close(started)
		<-ctx.Done()
		return classified(transport.ClassTransient, 0, "request_canceled: x")
	})
	f := newRunnerFixture(t, flow)
	require.Equal(t, 1, f.runner.Tick(f.clock.Now()))
	<-started
	f.runner.Stop()
	done := make(chan struct{})
	go func() { f.runner.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still running")
	}
	row := f.loadFlow("f")
	require.Zero(t, row.FailedPolls)
	require.Empty(t, row.LastPollStatus)
	require.False(t, row.NextPollAt.After(f.clock.Now()), "the interrupted poll is repeated after the restart")
	require.Zero(t, f.runner.Tick(f.clock.Now()))
}

func TestUpdateFlow(t *testing.T) {
	flow := polling("f", func(context.Context, *PollRun) error { return nil })
	flows := []Flow{flow}
	f := newRunnerFixture(t, flow)
	update := func(enabled bool, interval int) integrationModel.HubFlow {
		row, err := UpdateFlow(f.db, flows, FlowSettings{Flow: "f", Enabled: enabled, IntervalMinutes: interval, OperatorID: 7}, f.clock.Now())
		require.NoError(t, err)
		return row
	}
	f.enqueue(flow, "E1", 1, "a")
	row := update(false, 5)
	require.False(t, row.Enabled)
	require.EqualValues(t, 7, row.UpdatedBy)
	require.Zero(t, f.tick())
	require.Equal(t, integrationModel.HubStatusPending, loadTask(t, f.db, "E1").Status)

	f.setFlow("f", map[string]any{"hold_until": testStart.Add(time.Hour), "hold_reason": "x", "next_poll_at": testStart.Add(time.Hour), "failed_polls": 4})
	f.clock.Advance(time.Minute)
	row = update(true, 10)
	require.Equal(t, f.clock.Now(), row.NextPollAt.UTC())
	require.Equal(t, f.clock.Now(), row.PollOKAt.UTC())
	require.Nil(t, row.HoldUntil)
	require.Empty(t, row.HoldReason)
	require.Zero(t, row.FailedPolls)
	require.Equal(t, 10, row.IntervalMinutes)

	// A longer interval must not delay the next poll; a shorter one may bring
	// it forward.
	f.setFlow("f", map[string]any{"next_poll_at": testStart.Add(20 * time.Minute)})
	require.Equal(t, testStart.Add(20*time.Minute), update(true, 1440).NextPollAt.UTC())
	require.Equal(t, testStart.Add(6*time.Minute), update(true, 5).NextPollAt.UTC())

	for name, in := range map[string]FlowSettings{
		"unknown flow": {Flow: "nope", Enabled: true, IntervalMinutes: 5},
		"interval":     {Flow: "f", Enabled: true, IntervalMinutes: 7},
	} {
		_, err := UpdateFlow(f.db, flows, in, f.clock.Now())
		require.ErrorIs(t, err, ErrInvalidFlow, name)
	}
}

func TestUpdateFlowBeforeFirstTick(t *testing.T) {
	db := newHubTestDB(t)
	flow := polling("f", func(context.Context, *PollRun) error { return nil })
	row, err := UpdateFlow(db, []Flow{flow}, FlowSettings{Flow: "f", Enabled: true, IntervalMinutes: 5}, testStart)
	require.NoError(t, err)
	require.True(t, row.Enabled)
	noPoll, err := UpdateFlow(db, []Flow{flowOf("g", okStep)}, FlowSettings{Flow: "g", Enabled: true}, testStart)
	require.NoError(t, err)
	require.True(t, noPoll.Enabled)
}

func TestRequestPoll(t *testing.T) {
	polls := 0
	flow, push := polling("f", func(context.Context, *PollRun) error { polls++; return nil }), flowOf("push", okStep)
	flows := []Flow{flow, push}
	f := newRunnerFixture(t, flows...)
	f.tick()
	f.clock.Advance(time.Minute)
	f.tick()
	require.Equal(t, 1, polls)
	require.NoError(t, RequestPoll(f.db, flows, "f", f.clock.Now()))
	f.tick()
	require.Equal(t, 2, polls)
	f.setFlow("f", map[string]any{"enabled": false})
	for _, name := range []string{"f", "push", "nope"} {
		err := RequestPoll(f.db, flows, name, f.clock.Now())
		require.ErrorIs(t, err, ErrInvalidFlow, name)
		require.False(t, strings.Contains(err.Error(), "\n"))
	}
}
