package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

// fakeDocuments keeps one document in memory.
type fakeDocuments struct {
	calls       int
	logins      int
	kicked      bool // the next query has to log in again
	otherLogin  *fakeDocuments
	pagingIDs   []any
	ref         kingdee.Ref
	external    string
	value       string
	entries     int
	status      string
	createErr   error
	secondRef   *kingdee.Ref
	loseEntries bool
	stuckStatus bool
}

func (f *fakeDocuments) TestConnection(context.Context) error {
	f.calls++
	f.logins++
	if f.otherLogin != nil {
		f.otherLogin.kicked = true
	}
	return nil
}

func (f *fakeDocuments) LoginCount() int { return f.logins }

func (f *fakeDocuments) Query(_ context.Context, q kingdee.BillQuery) ([][]any, error) {
	f.calls++
	if f.kicked {
		f.kicked = false
		f.logins++
	}
	var rows [][]any
	switch {
	case q.FormID == "BD_MATERIAL":
		for _, id := range f.pagingIDs {
			rows = append(rows, []any{id})
		}
	case q.FilterString != "F_ABC_No = '"+f.external+"'":
		return nil, fmt.Errorf("unexpected filter %s", q.FilterString)
	case strings.Contains(q.FieldKeys, "FEntity_FEntryID"):
		for i := range f.entries {
			rows = append(rows, []any{f.ref.ID, i})
		}
	default:
		rows = append(rows, []any{f.ref.ID, f.value})
	}
	return rows, nil
}

func (f *fakeDocuments) Create(_ context.Context, req kingdee.CreateRequest) (kingdee.Ref, bool, error) {
	f.calls++
	if f.createErr != nil {
		return kingdee.Ref{}, false, f.createErr
	}
	if f.external == req.ExternalNo {
		if f.secondRef != nil {
			return *f.secondRef, true, nil
		}
		return f.ref, false, nil
	}
	f.external, f.status, f.value = req.ExternalNo, "A", "old"
	return f.ref, true, nil
}

func (f *fakeDocuments) Update(_ context.Context, req kingdee.UpdateRequest) (kingdee.Ref, error) {
	f.calls++
	if req.ID != f.ref.ID {
		return kingdee.Ref{}, errors.New("wrong id")
	}
	f.value = req.Model[req.Fields[0]].(string)
	if f.loseEntries {
		f.entries--
	}
	return f.ref, nil
}

func (f *fakeDocuments) set(status string) error {
	f.calls++
	if !f.stuckStatus {
		f.status = status
	}
	return nil
}
func (f *fakeDocuments) Submit(context.Context, kingdee.Form, []string) error  { return f.set("B") }
func (f *fakeDocuments) Audit(context.Context, kingdee.Form, []string) error   { return f.set("C") }
func (f *fakeDocuments) UnAudit(context.Context, kingdee.Form, []string) error { return f.set("D") }
func (f *fakeDocuments) Statuses(_ context.Context, _ kingdee.Form, numbers []string) (map[string][]string, error) {
	f.calls++
	return map[string][]string{numbers[0]: {f.status}}, nil
}

func newFake(rows int) *fakeDocuments {
	f := &fakeDocuments{ref: kingdee.Ref{ID: "9", Number: "X9"}, entries: 2}
	for i := range rows {
		f.pagingIDs = append(f.pagingIDs, i)
	}
	return f
}

func smokeOptions(write, audit bool) options {
	o := options{queryForm: "BD_MATERIAL", queryKey: "FMATERIALID", confirmAccount: "acct", audit: audit}
	if write {
		o.spec = &writeSpec{Form: "BD_X", ExternalField: "F_ABC_No", EntryKeyField: "FEntity_FEntryID", UpdateField: "FNote", UpdateValue: "new", Model: map[string]any{"FName": "n"}}
	}
	return o
}

func runSmoke(f *fakeDocuments, o options) (string, error) {
	return runSmokeWith(f, &fakeDocuments{}, o)
}

func runSmokeWith(f, second *fakeDocuments, o options) (string, error) {
	var output bytes.Buffer
	err := runSteps(context.Background(), &output, f, second, "acct", o, time.Date(2026, 12, 25, 1, 2, 3, 0, time.UTC))
	return output.String(), err
}

func TestReadStepsPass(t *testing.T) {
	out, err := runSmoke(newFake(1200), smokeOptions(false, false))
	require.NoError(t, err)
	require.Contains(t, out, "共 1200 行，去重后 1200 行")
	require.NotContains(t, out, "不能证明分页正确")
	require.Equal(t, 3, strings.Count(out, "[通过]"))
	require.Contains(t, out, "没有互相踢下线")
}

func TestReportsSessionsKickingEachOther(t *testing.T) {
	f := newFake(1200)
	out, err := runSmokeWith(f, &fakeDocuments{otherLogin: f}, smokeOptions(false, false))
	require.NoError(t, err)
	require.Contains(t, out, "会互相踢下线")
	require.NotContains(t, out, "没有互相踢下线")
}

func TestPagingStepFailsOnDuplicates(t *testing.T) {
	f := newFake(1200)
	f.pagingIDs[1100] = f.pagingIDs[3]
	out, err := runSmoke(f, smokeOptions(true, false))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "[失败]")
	require.Empty(t, f.external)
}

func TestPagingStepWarnsWhenTooFewRows(t *testing.T) {
	out, err := runSmoke(newFake(1000), smokeOptions(false, false))
	require.NoError(t, err)
	require.Contains(t, out, "数据不足 1001 条，不能证明分页正确")
}

func TestWriteRefusesOtherAccount(t *testing.T) {
	f := newFake(1200)
	o := smokeOptions(true, false)
	o.confirmAccount = "other"
	_, err := runSmoke(f, o)
	require.ErrorContains(t, err, "账套")
	require.Zero(t, f.calls)
}

func TestWriteStepsPass(t *testing.T) {
	f := newFake(1200)
	out, err := runSmoke(f, smokeOptions(true, false))
	require.NoError(t, err)
	require.Equal(t, "SMOKE-20261225010203", f.external)
	require.Equal(t, "new", f.value)
	require.Equal(t, 6, strings.Count(out, "[通过]"))
	require.Contains(t, out, "请在金蝶删除测试单据 X9")
	require.Equal(t, "A", f.status)
}

func TestDuplicateCreateFails(t *testing.T) {
	f := newFake(1200)
	f.secondRef = &kingdee.Ref{ID: "10", Number: "X10"}
	out, err := runSmoke(f, smokeOptions(true, false))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "请在金蝶删除测试单据 X9、X10")
}

func TestUpdateFailsWhenEntriesChange(t *testing.T) {
	f := newFake(1200)
	f.loseEntries = true
	out, err := runSmoke(f, smokeOptions(true, false))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "分录行数由 2 变为 1")
}

func TestAuditSteps(t *testing.T) {
	f := newFake(1200)
	out, err := runSmoke(f, smokeOptions(true, true))
	require.NoError(t, err)
	require.Equal(t, 9, strings.Count(out, "[通过]"))
	require.Equal(t, "D", f.status)

	f = newFake(1200)
	f.stuckStatus = true
	out, err = runSmoke(f, smokeOptions(true, true))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "状态为 A")
	require.Contains(t, out, "请在金蝶删除测试单据 X9")
}

func TestFailurePrintsClassAndCode(t *testing.T) {
	f := newFake(1200)
	f.createErr = &transport.Error{Class: transport.ClassRejected, Code: 11, Err: errors.New("remote_error: 客户不存在")}
	out, err := runSmoke(f, smokeOptions(true, false))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "类别=rejected 错误码=11 remote_error: 客户不存在")
	require.NotContains(t, out, "请在金蝶删除")

	f = newFake(1200)
	f.createErr = &transport.Error{Class: transport.ClassUnknown, Err: errors.New("network_timeout: x")}
	out, _ = runSmoke(f, smokeOptions(true, false))
	require.Contains(t, out, "可能已经建单，请在金蝶按外部单号 SMOKE-20261225010203 查找并删除")
}
