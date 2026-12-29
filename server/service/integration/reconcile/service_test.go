package reconcile

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// start is 08:00 in Beijing.
var start = time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "r.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}, &integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubAPIUsage{},
		&integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingSchedule{}, &integrationModel.KingdeeLingxingCursor{}, &integrationModel.KingdeeLingxingRecord{},
	))
	return db
}

// fixture has one check, "c", whose outcome the test decides.
type fixture struct {
	*Service
	t      *testing.T
	runs   int
	active bool
	result Result
	err    error
	panics bool
	logs   *observer.ObservedLogs
}

func newFixture(t *testing.T) *fixture {
	core, logs := observer.New(zapcore.InfoLevel)
	f := &fixture{t: t, active: true, logs: logs}
	f.Service = NewService(newDB(t), []Check{{
		Name: "c", Title: "C", Active: func(*gorm.DB) (bool, error) { return f.active, nil },
		Run: func(context.Context, *Sources) (Result, error) {
			f.runs++
			if f.panics {
				panic("marker")
			}
			return f.result, f.err
		},
	}}, zap.New(core))
	return f
}

func (f *fixture) reconcile(now time.Time) CheckView {
	f.t.Helper()
	require.NoError(f.t, f.Request(now))
	ran, err := f.Tick(context.Background(), now)
	require.NoError(f.t, err)
	require.True(f.t, ran)
	return f.view(now)
}

func (f *fixture) view(now time.Time) CheckView {
	f.t.Helper()
	overview, err := f.Overview(now)
	require.NoError(f.t, err)
	require.False(f.t, overview.Running)
	return overview.Checks[0]
}

func (f *fixture) items(filter Filter) []integrationModel.HubReconcileItem {
	f.t.Helper()
	list, total, err := f.Items(filter)
	require.NoError(f.t, err)
	require.EqualValues(f.t, len(list), total)
	return list
}

func TestRunsOnceADay(t *testing.T) {
	f := newFixture(t)
	tick := func(at time.Time) bool {
		ran, err := f.Tick(context.Background(), at)
		require.NoError(t, err)
		return ran
	}
	overview, err := f.Overview(start)
	require.NoError(t, err)
	require.False(t, overview.Enabled)
	require.Equal(t, "06:30", overview.RunAt)
	require.False(t, tick(start.AddDate(0, 0, 2)), "off by default")

	for _, bad := range []string{"", "6:30", "24:00", "06:60", "06:30:00"} {
		require.ErrorIs(t, f.Save(true, bad, 1, start), ErrInvalid, bad)
	}
	require.NoError(t, f.Save(true, "09:00", 7, start))
	due := start.Add(time.Hour)
	require.False(t, tick(due.Add(-time.Second)))
	require.True(t, tick(due))
	require.False(t, tick(due.Add(time.Minute)))
	require.False(t, tick(due.Add(24*time.Hour-time.Second)))
	require.True(t, tick(due.Add(24*time.Hour)))
	require.NoError(t, f.Save(false, "09:00", 7, due))
	require.False(t, tick(due.AddDate(0, 0, 3)))
	require.Equal(t, 2, f.runs)
}

func TestOneRunAtATime(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, f.Request(start))
	overview, err := f.Overview(start)
	require.NoError(t, err)
	require.True(t, overview.Running)
	// Another process works on it, and then dies.
	require.NoError(t, f.db.Model(&integrationModel.HubReconcileSetting{}).Where("1 = 1").Update("lease_until", start.Add(leaseTime)).Error)
	require.ErrorIs(t, f.Request(start.Add(time.Minute)), ErrInvalid)
	ran, err := f.Tick(context.Background(), start.Add(time.Minute))
	require.NoError(t, err)
	require.False(t, ran)
	ran, err = f.Tick(context.Background(), start.Add(leaseTime))
	require.NoError(t, err)
	require.True(t, ran)
	require.Equal(t, 1, f.runs)
	f.view(start.Add(leaseTime))
}

func TestDifferencesComeStayAndGo(t *testing.T) {
	f := newFixture(t)
	f.result = Result{Compared: 5, Differences: []Difference{{"A_1", TargetMissing, "one"}, {"AB1", NotHandled, "two"}, {"A_1", TargetMissing, "again"}}}
	view := f.reconcile(start)
	require.Equal(t, []any{integrationModel.ReconcileCheckSuccess, 5, int64(2)}, []any{view.Status, view.Compared, view.Open})
	require.Len(t, f.items(Filter{BizKey: "A_"}), 1, "the underscore is no wildcard")
	kept := f.items(Filter{Kind: TargetMissing})[0]

	next := start.AddDate(0, 0, 1)
	f.result = Result{Compared: 4, Differences: []Difference{{"A_1", TargetMissing, "new text"}}}
	require.EqualValues(t, 1, f.reconcile(next).Open)
	item := f.items(Filter{})[0]
	require.Equal(t, []any{kept.ID, "new text"}, []any{item.ID, item.Detail})
	require.True(t, item.FirstSeenAt.Equal(start))
	require.True(t, item.LastSeenAt.Equal(next))

	f.result = Result{}
	require.Zero(t, f.reconcile(next.Add(time.Hour)).Open)
	require.Empty(t, f.items(Filter{}))
}

func TestIgnoredUntilGone(t *testing.T) {
	f := newFixture(t)
	f.result = Result{Differences: []Difference{{"A", TargetMissing, "one"}}}
	f.reconcile(start)
	id := f.items(Filter{})[0].ID
	act := func(action, reason string) int64 {
		t.Helper()
		done, err := f.Act(action, []uint{id}, reason, 9)
		require.NoError(t, err)
		return done
	}
	for _, reason := range []string{" ", string(make([]rune, 201))} {
		_, err := f.Act(ActionIgnore, []uint{id}, reason, 9)
		require.ErrorIs(t, err, ErrInvalid)
	}
	_, err := f.Act("delete", []uint{id}, "", 9)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = f.Act(ActionRestore, nil, "", 9)
	require.ErrorIs(t, err, ErrInvalid)
	_, err = f.Act(ActionRestore, make([]uint, 101), "", 9)
	require.ErrorIs(t, err, ErrInvalid)

	require.EqualValues(t, 1, act(ActionIgnore, " 财务已手工删除 "))
	require.Zero(t, act(ActionIgnore, "again"))
	view := f.reconcile(start.Add(time.Hour))
	require.Equal(t, []int64{0, 1}, []int64{view.Open, view.Ignored})
	item := f.items(Filter{Status: integrationModel.ReconcileItemIgnored})[0]
	require.Equal(t, []any{"财务已手工删除", uint(9)}, []any{item.Reason, item.OperatorID})
	require.EqualValues(t, 1, act(ActionRestore, ""))
	require.Empty(t, f.items(Filter{Status: integrationModel.ReconcileItemOpen})[0].Reason)

	act(ActionIgnore, "x")
	f.result.Differences = nil
	f.reconcile(start.Add(2 * time.Hour))
	f.result.Differences = []Difference{{"A", TargetMissing, "one"}}
	require.EqualValues(t, 1, f.reconcile(start.Add(3*time.Hour)).Open, "it came back")
}

// A comparison that failed must not look like one without differences.
func TestFailureKeepsDifferences(t *testing.T) {
	f := newFixture(t)
	f.result = Result{Compared: 3, Differences: []Difference{{"A", TargetMissing, "one"}}}
	f.reconcile(start)
	for i, test := range []struct {
		err    error
		text   string
		logged bool
	}{
		{Problem("先处理"), "先处理", false},
		{errors.New("SELECT marker"), "对账出错，详情请查看服务日志", true},
		{fmt.Errorf("x: %w", context.DeadlineExceeded), "对账时间太长，已停止", true},
		{transport.WithClass(transport.ClassTransient, errors.New("kingdee is away")), "kingdee is away", false},
	} {
		f.err = test.err
		view := f.reconcile(start.Add(time.Duration(i+1) * time.Hour))
		require.Equal(t, []any{integrationModel.ReconcileCheckFailed, test.text, int64(1), 3}, []any{view.Status, view.Message, view.Open, view.Compared})
		require.True(t, view.OKAt.Equal(start))
		require.Equal(t, test.logged, len(f.logs.TakeAll()) > 0)
	}
	f.err, f.panics = nil, true
	require.Equal(t, integrationModel.ReconcileCheckFailed, f.reconcile(start.Add(9*time.Hour)).Status)

	f.panics = false
	require.Empty(t, f.reconcile(start.Add(10*time.Hour)).Message)
	runs := f.runs
	f.active = false
	view := f.reconcile(start.Add(11 * time.Hour))
	require.Equal(t, []any{integrationModel.ReconcileCheckSkipped, int64(0), runs}, []any{view.Status, view.Open, f.runs})
}

func TestPolled(t *testing.T) {
	db := newDB(t)
	at := start.Add(-time.Hour)
	require.NoError(t, db.Create(&integrationModel.HubFlow{Flow: "f", IntervalMinutes: 30, LastPollAt: &at, LastPollStatus: integrationModel.HubPollSuccess}).Error)
	s := &Sources{DB: db, Now: start}
	until, err := s.Polled("f")
	require.NoError(t, err)
	require.True(t, until.Equal(at.Add(-Grace)))
	for column, value := range map[string]any{"last_poll_status": integrationModel.HubPollFailed, "last_poll_at": start.Add(-27 * time.Hour), "pending_removals": 4} {
		require.NoError(t, db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Updates(map[string]any{"last_poll_status": integrationModel.HubPollSuccess, "last_poll_at": at, "pending_removals": 0}).Error)
		require.NoError(t, db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Update(column, value).Error)
		_, err := s.Polled("f")
		require.ErrorAs(t, err, new(problem), column)
	}
}
