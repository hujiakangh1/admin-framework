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
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

// snapshotFixture runs a flow whose source returns items, or pollErr.
type snapshotFixture struct {
	*runnerFixture
	flow    Flow
	items   []SnapshotItem
	pollErr error
	ran     []string
}

func newSnapshotFixture(t *testing.T) *snapshotFixture {
	s := &snapshotFixture{}
	s.flow = flowOf("f", func(_ context.Context, x *Exec) error { s.ran = append(s.ran, x.BizKey); return nil })
	s.flow.Interval, s.flow.Poll = 5*time.Minute, func(_ context.Context, p *PollRun) error {
		if s.pollErr != nil {
			return s.pollErr
		}
		return p.EmitSnapshot(s.items)
	}
	s.runnerFixture = newRunnerFixture(t, s.flow)
	return s
}

func item(key string, state SourceState, payload string) SnapshotItem {
	return SnapshotItem{BizKey: key, State: state, Payload: payload + string(state)}
}

// roster returns n items, of which the first inactive ones are inactive and
// the next missing ones are missing.
func roster(n, inactive, missing int) []SnapshotItem {
	items := make([]SnapshotItem, n)
	for i := range items {
		state := SourceActive
		if i < inactive {
			state = SourceInactive
		} else if i < inactive+missing {
			state = SourceMissing
		}
		items[i] = item(fmt.Sprintf("D%d", i), state, "")
	}
	return items
}

// poll polls items five minutes later and returns the tasks that ran.
func (s *snapshotFixture) poll(items []SnapshotItem) []string {
	s.t.Helper()
	s.clock.Advance(5 * time.Minute)
	s.items, s.ran = items, nil
	require.Equal(s.t, 1, s.tick())
	return s.ran
}

func (s *snapshotFixture) source(key string) integrationModel.HubSourceItem {
	s.t.Helper()
	var row integrationModel.HubSourceItem
	require.NoError(s.t, s.db.Where("key_hash = ?", integrationModel.HubKeyHash("f", key)).First(&row).Error)
	return row
}

func (s *snapshotFixture) pending() int { return s.loadFlow("f").PendingRemovals }

func (s *snapshotFixture) approve(count int) error {
	return ApproveRemovals(s.db, []Flow{s.flow}, "f", count, 7, s.clock.Now())
}

func TestSnapshotOnlyEnqueuesChanges(t *testing.T) {
	s := newSnapshotFixture(t)
	items := []SnapshotItem{item("D1", SourceActive, "a"), item("D2", SourceActive, "a")}
	require.Equal(t, []string{"D1", "D2"}, s.poll(items))
	require.Empty(t, s.poll(items))
	require.Equal(t, []string{"D2"}, s.poll([]SnapshotItem{items[0], item("D2", SourceActive, "b")}))
	require.EqualValues(t, 1, loadTask(t, s.db, "D2").SourceVersion)
}

func TestSnapshotLeavesUnmentionedItems(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(10, 0, 0))
	require.Empty(t, s.poll(roster(4, 0, 0)))
	require.Equal(t, string(SourceActive), s.source("D9").State)
	require.Zero(t, s.pending())
}

func TestSnapshotRemovalLimit(t *testing.T) {
	for _, tc := range []struct {
		known, inactive, missing int
		held                     bool
	}{
		{100, 3, 0, false},
		{100, 5, 0, false},
		{100, 6, 0, true},
		{100, 3, 3, true},
		{100, 0, 6, true},
		{10, 3, 0, false},
		{10, 4, 0, true},
		{4, 4, 0, true},
	} {
		t.Run(fmt.Sprintf("%+v", tc), func(t *testing.T) {
			s := newSnapshotFixture(t)
			s.poll(roster(tc.known, 0, 0))
			ran := s.poll(roster(tc.known, tc.inactive, tc.missing))
			removals := tc.inactive + tc.missing
			if tc.held {
				require.Empty(t, ran)
				require.Equal(t, removals, s.pending())
				return
			}
			require.Len(t, ran, removals)
			require.Zero(t, s.pending())
		})
	}
}

func TestFirstSnapshotIsNeverHeld(t *testing.T) {
	s := newSnapshotFixture(t)
	require.Len(t, s.poll(roster(10, 10, 0)), 10)
	require.Zero(t, s.pending())
}

// Only changes since the last snapshot count, not everything that is off.
func TestSnapshotCountsNewRemovalsOnly(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(100, 0, 0))
	require.Len(t, s.poll(roster(100, 4, 0)), 4)
	require.Len(t, s.poll(roster(100, 4, 4)), 4)
	require.Empty(t, s.poll(roster(100, 4, 4)))
	require.Zero(t, s.pending())
}

func TestPendingSnapshotChangesNothing(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(10, 0, 0))
	items := append(roster(10, 4, 3), item("NEW", SourceActive, "a"))
	require.Empty(t, s.poll(items))
	row := s.loadFlow("f")
	require.Equal(t, 7, row.PendingRemovals)
	require.Equal(t, integrationModel.HubPollSuccess, row.LastPollStatus)
	require.Equal(t, string(SourceActive), s.source("D0").State)
	var count int64
	require.NoError(t, s.db.Model(&integrationModel.HubTask{}).Where("biz_key = ?", "NEW").Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, s.db.Model(&integrationModel.HubSourceItem{}).Count(&count).Error)
	require.EqualValues(t, 10, count)

	overview, err := NewAdmin(s.db, []Flow{s.flow}).Overview(s.clock.Now())
	require.NoError(t, err)
	require.Equal(t, []Alert{{AlertRemovalsPending, "有 7 个停用或缺失等待确认，这批数据还没有处理"}}, overview.Flows[0].Alerts)
}

func TestApprovalAllowsOneSnapshot(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	require.Empty(t, s.poll(roster(20, 7, 0)))
	require.NoError(t, s.approve(7))
	require.Equal(t, s.clock.Now(), s.loadFlow("f").NextPollAt.UTC())
	s.ran = nil
	s.tick()
	require.Len(t, s.ran, 7)
	row := s.loadFlow("f")
	require.Zero(t, row.PendingRemovals)
	require.Nil(t, row.ApprovedUntil)
	require.EqualValues(t, 7, row.ApprovedBy, "who approved last stays on record")
	require.Empty(t, s.poll(roster(20, 14, 0)))
	require.Equal(t, 7, s.pending())
}

func TestApprovalDoesNotCoverMore(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	require.Empty(t, s.poll(roster(20, 9, 0)))
	require.Equal(t, 9, s.pending())
	require.Empty(t, s.poll(roster(20, 7, 0)), "the approval was used up")
	require.Equal(t, 7, s.pending())
}

func TestApprovalExpires(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	s.clock.Advance(56 * time.Minute)
	require.Empty(t, s.poll(roster(20, 7, 0)))
	require.Equal(t, 7, s.pending())
}

func TestApprovalMustMatchThePage(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	require.EqualError(t, s.approve(0), "流程参数错误：流程“f”没有等待确认的停用")
	s.poll(roster(20, 9, 0))
	err := s.approve(7)
	require.ErrorIs(t, err, ErrInvalidFlow)
	require.EqualError(t, err, "流程参数错误：待确认数量已变成 9，请刷新后重新核对")
	s.setFlow("f", map[string]any{"enabled": false})
	require.EqualError(t, s.approve(9), "流程参数错误：流程“f”已关闭，请先开启")
	require.Nil(t, s.loadFlow("f").ApprovedUntil)
	require.ErrorIs(t, ApproveRemovals(s.db, []Flow{s.flow}, "x", 9, 7, s.clock.Now()), ErrInvalidFlow)
}

func TestFailedPollKeepsPendingState(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	s.pollErr = classified(transport.ClassTransient, 0, "network_error: x")
	require.Empty(t, s.poll(nil))
	row := s.loadFlow("f")
	require.Equal(t, 7, row.PendingRemovals)
	require.NotNil(t, row.ApprovedUntil)
	require.Equal(t, string(SourceActive), s.source("D0").State)
	s.pollErr = nil
	require.Len(t, s.poll(roster(20, 7, 0)), 7)
}

func TestSmallerSnapshotClearsPending(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.Len(t, s.poll(roster(20, 1, 0)), 1)
	require.Zero(t, s.pending())
}

func TestBadSnapshotSavesNothing(t *testing.T) {
	for name, bad := range map[string]SnapshotItem{
		"long key":     item(strings.Repeat("x", 129), SourceActive, "a"),
		"repeated key": item("D1", SourceActive, "b"),
		"no state":     {BizKey: "D2", Payload: "a"},
		"payload":      {BizKey: "D2", State: SourceActive, Payload: func() {}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSnapshotFixture(t)
			require.Empty(t, s.poll([]SnapshotItem{item("D1", SourceActive, "a"), bad}))
			require.Equal(t, integrationModel.HubPollFailed, s.loadFlow("f").LastPollStatus)
			for _, model := range []any{&integrationModel.HubTask{}, &integrationModel.HubSourceItem{}} {
				var count int64
				require.NoError(t, s.db.Model(model).Count(&count).Error)
				require.Zero(t, count)
			}
		})
	}
}

func TestSnapshotRollsBackTogether(t *testing.T) {
	s := newSnapshotFixture(t)
	require.NoError(t, s.db.Migrator().DropTable(&integrationModel.HubSourceItem{}))
	require.Empty(t, s.poll(roster(2, 0, 0)))
	var count int64
	require.NoError(t, s.db.Model(&integrationModel.HubTask{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestReappearedItemIsActive(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll([]SnapshotItem{item("D1", SourceActive, "a")})
	require.Equal(t, []string{"D1"}, s.poll([]SnapshotItem{item("D1", SourceMissing, "a")}))
	row := s.source("D1")
	require.Equal(t, string(SourceMissing), row.State)
	require.Equal(t, s.clock.Now(), row.MissingSince.UTC())
	missing := s.clock.Now()
	s.poll([]SnapshotItem{item("D1", SourceMissing, "a")})
	require.Equal(t, missing, s.source("D1").MissingSince.UTC())
	require.Equal(t, []string{"D1"}, s.poll([]SnapshotItem{item("D1", SourceActive, "a")}))
	row = s.source("D1")
	require.Equal(t, string(SourceActive), row.State)
	require.Nil(t, row.MissingSince)
}

func TestKnownListsActiveItems(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll([]SnapshotItem{item("D1", SourceActive, "a"), item("D2", SourceInactive, "a"), item("D3", SourceMissing, "a")})
	known, err := (&PollRun{flow: s.flow, queue: s.queue}).Known()
	require.NoError(t, err)
	require.Equal(t, []string{"D1"}, known)
	known, err = (&PollRun{flow: s.flow, queue: s.queue}).Known(SourceInactive, SourceMissing)
	require.NoError(t, err)
	require.Equal(t, []string{"D2", "D3"}, known)
	known, err = (&PollRun{flow: twoSteps("g"), queue: s.queue}).Known()
	require.NoError(t, err)
	require.Empty(t, known, "another flow")
}

func TestBeisenClientIsNew(t *testing.T) {
	s := newSnapshotFixture(t)
	run := &PollRun{flow: s.flow, queue: s.queue, connections: s.runner.connections}
	_, err := run.Beisen()
	var classified *transport.Error
	require.True(t, errors.As(err, &classified))
	require.Equal(t, transport.ClassConnection, classified.Class)

	secret, err := testCodec(t, testKey).Encrypt("secret-value")
	require.NoError(t, err)
	require.NoError(t, s.db.Create(&integrationModel.KingdeeLingxingConfig{Name: "b", SystemType: integrationModel.SystemTypeBeisen, BaseURL: "https://example.test", AppKey: "app", AppSecretEncrypted: secret, IsActive: true, IsDefault: true}).Error)
	first, err := run.Beisen()
	require.NoError(t, err)
	second, err := run.Beisen()
	require.NoError(t, err)
	require.NotSame(t, first, second, "scrolling queries of two polls must not mix")
}

// Flows that take snapshots at the same minute must not block each other, and
// each keeps its own list.
func TestFlowsTakeSnapshotsAtTheSameTime(t *testing.T) {
	f := newQueueFixture(t)
	run := rand.Text() // rows deleted by an earlier run would add locks on MySQL
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range errs {
		flow := twoSteps(fmt.Sprintf("flow%d-%s", i, run))
		_, err := UpdateFlow(f.db, []Flow{flow}, FlowSettings{Flow: flow.Name, Enabled: true}, f.clock.Now())
		require.NoError(t, err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := &PollRun{flow: flow, queue: f.queue}
			for round := range 5 {
				items := roster((round+1)*20, round, 0)
				if errs[i] = p.EmitSnapshot(items); errs[i] != nil {
					return
				}
			}
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	for _, model := range []any{&integrationModel.HubTask{}, &integrationModel.HubSourceItem{}} {
		var count int64
		require.NoError(t, f.db.Model(model).Count(&count).Error)
		require.EqualValues(t, 6*100, count)
	}
}

func (s *snapshotFixture) toggle(on bool) {
	s.t.Helper()
	_, err := UpdateFlow(s.db, []Flow{s.flow}, FlowSettings{Flow: "f", Enabled: on, IntervalMinutes: 5}, s.clock.Now())
	require.NoError(s.t, err)
}

// Switching the flow off is how an operator takes a confirmation back.
func TestSwitchingOffCancelsApproval(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	s.toggle(false)
	s.toggle(true)
	require.Zero(t, s.pending())
	require.ErrorContains(t, s.approve(7), "没有等待确认的停用", "the old number means nothing any more")
	require.Empty(t, s.poll(roster(20, 7, 0)))
	require.Equal(t, 7, s.pending())
}

func TestChangingTheIntervalKeepsApproval(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	_, err := UpdateFlow(s.db, []Flow{s.flow}, FlowSettings{Flow: "f", Enabled: true, IntervalMinutes: 10}, s.clock.Now())
	require.NoError(t, err)
	require.Len(t, s.poll(roster(20, 7, 0)), 7)
}

// The flow is switched off while its poll is still reading the source.
func TestSnapshotOfASwitchedOffFlowIsDropped(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	poll := s.flow.Poll
	s.runner.flows[0].Poll = func(ctx context.Context, p *PollRun) error {
		s.toggle(false)
		return poll(ctx, p)
	}
	require.Empty(t, s.poll(append(roster(20, 1, 0), item("NEW", SourceActive, "a"))))
	require.Equal(t, string(SourceActive), s.source("D0").State)
	s.runner.flows[0].Poll = poll
	s.toggle(true)
	require.Len(t, s.poll(append(roster(20, 1, 0), item("NEW", SourceActive, "a"))), 2)
}

func TestApprovalCoversOnlyTheListedObjects(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 7, 0))
	require.NoError(t, s.approve(7))
	others := roster(20, 0, 0)
	for i := 10; i < 17; i++ {
		others[i] = item(others[i].BizKey, SourceInactive, "")
	}
	require.Empty(t, s.poll(others), "seven other objects")
	require.Equal(t, 7, s.pending())

	require.NoError(t, s.approve(7))
	fewer := roster(20, 0, 0)
	for i := 10; i < 15; i++ {
		fewer[i] = others[i]
	}
	require.Len(t, s.poll(fewer), 5)
}

// Approving that an object is missing does not approve switching it off.
func TestMissingObjectsNeedApprovalToBeSwitchedOff(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 0, 10))
	require.NoError(t, s.approve(10))
	require.Len(t, s.poll(roster(20, 0, 10)), 10)
	require.Empty(t, s.poll(roster(20, 10, 0)))
	require.Equal(t, 10, s.pending())
}

func TestApprovalOfMissingObjectsDoesNotCoverInactiveOnes(t *testing.T) {
	s := newSnapshotFixture(t)
	s.poll(roster(20, 0, 0))
	s.poll(roster(20, 0, 7))
	require.NoError(t, s.approve(7))
	require.Empty(t, s.poll(roster(20, 7, 0)))
	require.Equal(t, 7, s.pending())
}

func TestOverviewListsHeldObjects(t *testing.T) {
	s := newSnapshotFixture(t)
	view := func() FlowView {
		overview, err := NewAdmin(s.db, []Flow{s.flow}).Overview(s.clock.Now())
		require.NoError(t, err)
		return overview.Flows[0]
	}
	s.poll(roster(40, 0, 0))
	require.Equal(t, []HeldItem{}, view().PendingItems)
	s.poll(roster(40, 3, 1))
	require.Equal(t, []HeldItem{{"D0", SourceInactive}, {"D1", SourceInactive}, {"D2", SourceInactive}, {"D3", SourceMissing}}, view().PendingItems)
	s.poll(roster(40, 30, 0))
	require.Len(t, view().PendingItems, 20, "the page only shows the first ones")
	require.Equal(t, 30, view().PendingRemovals)
	s.poll(roster(40, 0, 0))
	require.Equal(t, []HeldItem{}, view().PendingItems)
}
