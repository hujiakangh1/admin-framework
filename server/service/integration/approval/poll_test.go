package approval

import (
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/stretchr/testify/require"
)

const (
	expenseFlow = "feishu_expense"
	paymentFlow = "feishu_payment"
)

func (f *flowFixture) tasks() []integrationModel.HubTask {
	f.t.Helper()
	var tasks []integrationModel.HubTask
	require.NoError(f.t, f.db.Order("id").Find(&tasks).Error)
	return tasks
}

func (f *flowFixture) item(code string) integrationModel.HubApprovalItem {
	f.t.Helper()
	var items []integrationModel.HubApprovalItem
	require.NoError(f.t, f.db.Where("instance_code = ?", code).Find(&items).Error)
	require.Len(f.t, items, 1)
	return items[0]
}

// poll is a round in which every poll has to work.
func (f *flowFixture) poll() {
	f.t.Helper()
	f.round()
	for _, name := range []string{expenseFlow, paymentFlow} {
		row := f.flowRow(name)
		require.Equal(f.t, integrationModel.HubPollSuccess, row.LastPollStatus, row.LastPollMessage)
	}
}

func externalNumbers(documents []document) (numbers []string) {
	for _, d := range documents {
		numbers = append(numbers, d.externalNo)
	}
	return numbers
}

func TestPollToDocument(t *testing.T) {
	f := newPollFixture(t)
	f.addForm(PurposeExpense, "A-2", "差旅报销", ready(t))
	f.addExpense("A-2", "I3", flowStart.AddDate(0, 0, 2))
	noSerial := f.addExpense("A-2", "I4", flowStart.AddDate(0, 0, 3))
	noSerial.serial = ""
	f.poll()
	require.Equal(t, []string{"S-I1_I1", "S-I3_I3", "I4"}, externalNumbers(f.documents(expenseDocument)))
	require.Equal(t, []string{"S-I2_I2"}, externalNumbers(f.documents(paymentDocument)))
	flows := map[string]string{}
	for _, task := range f.tasks() {
		require.Equal(t, integrationModel.HubStatusSuccess, task.Status, task.LastErrorMessage)
		flows[task.BizKey] = task.Flow
	}
	require.Equal(t, map[string]string{"S-I1_I1": expenseFlow, "S-I3_I3": expenseFlow, "I4": expenseFlow, "S-I2_I2": paymentFlow}, flows)
	item := f.item("I1")
	require.Equal(t, []any{"A-1", "S-I1_I1", false}, []any{item.ApprovalCode, item.BizKey, item.Reverted})
	require.Equal(t, flowStart.AddDate(0, 0, 1).UnixMilli(), item.Version)
	require.True(t, item.StartedAt.Equal(flowStart.AddDate(0, 0, 1).Add(-time.Hour)))
}

func TestPollStartTime(t *testing.T) {
	f := newPollFixture(t)
	f.addExpense("A-1", "early", flowStart.Add(-time.Millisecond))
	f.addExpense("A-1", "exact", flowStart)
	f.poll()
	require.Equal(t, []string{"S-I1_I1", "S-exact_exact"}, externalNumbers(f.documents(expenseDocument)))

	start := flowStart.Add(-time.Minute)
	f.switchForm(f.formOf("A-1").ID, true, &start)
	f.poll()
	require.Len(t, f.documents(expenseDocument), 3, "an earlier start brings the older ones")

	f.enableFlow(expenseFlow, false)
	f.addExpense("A-1", "flowOff", flowStart.AddDate(0, 0, 4))
	f.round()
	require.Len(t, f.documents(expenseDocument), 3)
	f.enableFlow(expenseFlow, true)
	f.poll()
	require.Len(t, f.documents(expenseDocument), 4)

	f.switchForm(f.formOf("A-1").ID, false, nil)
	f.addExpense("A-1", "formOff", flowStart.AddDate(0, 0, 5))
	f.poll()
	require.Len(t, f.documents(expenseDocument), 4)
	f.switchForm(f.formOf("A-1").ID, true, nil)
	f.poll()
	require.Len(t, f.documents(expenseDocument), 5)
}

func TestPollWindow(t *testing.T) {
	f := newPollFixture(t)
	old := func(code string, days int) {
		f.addExpense("A-1", code, f.now.Add(-time.Hour)).started = f.now.AddDate(0, 0, -days)
	}
	old("inside", 89)
	old("outside", 91)
	f.poll()
	require.ElementsMatch(t, []string{"S-I1_I1", "S-inside_inside"}, externalNumbers(f.documents(expenseDocument)))
	var expenseRanges [][2]int64
	for i, call := range f.feishu.takeCalls() {
		if call == "list A-1" {
			expenseRanges = append(expenseRanges, [2]int64{int64(i)})
		}
	}
	require.Len(t, expenseRanges, 3, "one query per 30 days")
	first, last := f.feishu.ranges[0][0], int64(0)
	for _, r := range f.feishu.ranges {
		first, last = min(first, r[0]), max(last, r[1])
	}
	require.Equal(t, f.now.UnixMilli(), last)
	require.Equal(t, (90*24*time.Hour - time.Millisecond).Milliseconds(), last-first)
}

func TestPollTwice(t *testing.T) {
	f := newPollFixture(t)
	f.poll()
	task := f.task("I1")
	f.books.change(func() { f.books.documents[expenseDocument] = nil })
	f.edit("I1", func(q *request) { q.serial, q.ended = "S-NEW", q.ended.Add(time.Second) })
	f.poll()
	f.poll()
	require.Len(t, f.tasks(), 2)
	require.Equal(t, []string{"success"}, f.history(task.ID), "it ran once")
	require.Equal(t, task.BizKey, f.task("I1").BizKey)
	require.Empty(t, f.documents(expenseDocument), "a document that finance has deleted stays deleted")
	require.Len(t, f.books.saves, 2)
}

func TestPollSurvivesAFailedRecord(t *testing.T) {
	f := newPollFixture(t)
	mend := f.breakTable("hub_approval_items")
	f.round()
	row := f.flowRow(expenseFlow)
	require.Equal(t, []string{integrationModel.HubPollFailed, "拉取出错，详情请查看服务日志"}, []string{row.LastPollStatus, row.LastPollMessage})
	require.Len(t, f.documents(expenseDocument), 1)
	mend()
	f.poll()
	f.poll()
	require.Len(t, f.tasks(), 2)
	require.Len(t, f.documents(expenseDocument), 1)
	require.Equal(t, []string{"success"}, f.history(f.task("I1").ID))
}

// Without an end time a person decides, and may have entered the document by
// hand. An end time that comes later must not undo that.
func TestPollWithoutAnEndTime(t *testing.T) {
	without := func(t *testing.T) (*flowFixture, integrationModel.HubTask) {
		f := newPollFixture(t)
		f.edit("I1", func(q *request) { q.ended = time.Time{} })
		f.poll()
		require.Equal(t, "end_time_missing", f.task("I1").LastErrorCode)
		return f, f.task("I1")
	}
	t.Run("ignored", func(t *testing.T) {
		f, got := without(t)
		_, err := hub.NewAdmin(f.db, f.flows).Act(hub.Action{Name: hub.ActionIgnore, IDs: []uint{got.ID}, Reason: "已手工录入", OperatorID: 1}, time.Now())
		require.NoError(t, err)
		f.edit("I1", func(q *request) { q.ended = flowStart.AddDate(0, 0, 1) })
		f.poll()
		require.Equal(t, integrationModel.HubStatusIgnored, f.task("I1").Status)
		require.Empty(t, f.documents(expenseDocument))

		f.edit("I1", func(q *request) { q.reverted = true })
		f.poll()
		require.True(t, f.item("I1").Reverted, "a revert is still noticed")
	})
	t.Run("retried", func(t *testing.T) {
		f, got := without(t)
		f.edit("I1", func(q *request) { q.ended = flowStart.AddDate(0, 0, 1) })
		f.poll()
		require.Equal(t, integrationModel.HubStatusManual, f.task("I1").Status)
		f.retry(got.ID)
		f.requireSucceeded(f.task("I1"), expenseDocument)
	})
}

func TestPollReverts(t *testing.T) {
	t.Run("after the document", func(t *testing.T) {
		f := newPollFixture(t)
		f.poll()
		f.edit("I1", func(q *request) { q.reverted = true })
		f.poll()
		got := f.task("I1")
		require.Equal(t, []string{"manual", "approval_reverted"}, []string{got.Status, got.LastErrorCode})
		require.True(t, f.item("I1").Reverted)
		history := f.history(got.ID)
		f.feishu.takeCalls()
		f.poll()
		require.Equal(t, history, f.history(got.ID))
		require.NotContains(t, f.feishu.takeCalls(), "read I1")

		// The list is behind for a moment.
		f.edit("I1", func(q *request) { q.reverted = false })
		f.poll()
		require.Equal(t, history, f.history(got.ID))
		require.True(t, f.item("I1").Reverted)
	})
	t.Run("before the document", func(t *testing.T) {
		f := newPollFixture(t)
		f.books.change(func() { f.books.rows["BD_Expense"] = "" })
		f.poll()
		require.Equal(t, "mapping_missing", f.task("I1").LastErrorCode)
		f.edit("I1", func(q *request) { q.status = "CANCELED" })
		f.poll()
		require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)
		history := f.history(f.task("I1").ID)
		require.Equal(t, "success: 审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理", history[len(history)-1])
		require.Empty(t, f.documents(expenseDocument))
	})
	t.Run("only missing from the list", func(t *testing.T) {
		f := newPollFixture(t)
		f.poll()
		f.edit("I1", func(q *request) { q.unlisted = true })
		f.poll()
		require.Contains(t, f.feishu.takeCalls(), "read I1")
		f.edit("I1", func(q *request) { q.unlisted = false })
		f.poll()
		require.Equal(t, []string{"success"}, f.history(f.task("I1").ID))
		require.False(t, f.item("I1").Reverted)
	})
	t.Run("the form is off", func(t *testing.T) {
		f := newPollFixture(t)
		f.poll()
		f.switchForm(f.formOf("A-1").ID, false, nil)
		f.addExpense("A-1", "I5", flowStart.AddDate(0, 0, 5))
		f.edit("I1", func(q *request) { q.reverted = true })
		f.poll()
		require.Equal(t, "approval_reverted", f.task("I1").LastErrorCode)
		require.Len(t, f.documents(expenseDocument), 1)
	})
	t.Run("too long ago", func(t *testing.T) {
		f := newPollFixture(t)
		f.poll()
		f.edit("I1", func(q *request) { q.reverted = true })
		f.now = flowStart.AddDate(0, 0, 92)
		f.feishu.takeCalls()
		f.poll()
		require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)
		require.NotContains(t, f.feishu.takeCalls(), "read I1")
	})
}

func TestPollKeepsGoingAfterABadForm(t *testing.T) {
	f := newPollFixture(t)
	f.addForm(PurposeExpense, "A-2", "差旅报销", ready(t))
	f.poll()
	f.addExpense("A-2", "I3", flowStart.AddDate(0, 0, 2))
	f.feishu.fail["A-1"] = `{"code":1390002,"msg":"approval code not found"}`
	f.feishu.takeCalls()
	f.round()
	require.Equal(t, []string{"S-I1_I1", "S-I3_I3"}, externalNumbers(f.documents(expenseDocument)))
	require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status, "nothing is known about its approvals")
	require.NotContains(t, f.feishu.takeCalls(), "read I1")
	row := f.flowRow(expenseFlow)
	require.Equal(t, integrationModel.HubPollFailed, row.LastPollStatus)
	require.Contains(t, row.LastPollMessage, "“日常报销”：")
	require.Contains(t, row.LastPollMessage, "1390002")
	require.NotContains(t, row.LastPollMessage, "差旅报销")
	require.Nil(t, row.HoldUntil)
	require.Zero(t, f.logs.FilterMessage("流程拉取出错").Len())

	delete(f.feishu.fail, "A-1")
	f.poll()
}

// Whoever replaces an approval switches its form off and may delete it in
// Feishu. That must not hide real failures for the next 90 days.
func TestPollForgetsAFormThatIsOffAndGone(t *testing.T) {
	f := newPollFixture(t)
	f.poll()
	f.switchForm(f.formOf("A-1").ID, false, nil)
	f.feishu.fail["A-1"] = `{"code":1390002,"msg":"approval code not found"}`
	f.poll()
	require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)

	f.feishu.fail["A-1"] = `{"code":1395001,"msg":"internal error"}`
	f.round()
	require.Equal(t, integrationModel.HubPollFailed, f.flowRow(expenseFlow).LastPollStatus, "this may pass, and reverts are waiting")
}

// One approval that cannot be read must not hide what happens to the others.
func TestPollKeepsGoingAfterABadApproval(t *testing.T) {
	for name, reply := range map[string]string{
		"refused":    `{"code":1390003,"msg":"instance code not found"}`,
		"unreadable": `{"code":0,"data":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newPollFixture(t)
			f.addExpense("A-1", "I3", flowStart.AddDate(0, 0, 2))
			f.poll()
			f.edit("I1", func(q *request) { q.unlisted = true })
			f.edit("I3", func(q *request) { q.reverted = true })
			f.feishu.fail["I1"] = reply
			f.round()
			require.Equal(t, "approval_reverted", f.task("I3").LastErrorCode)
			require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)
			row := f.flowRow(expenseFlow)
			require.Equal(t, integrationModel.HubPollFailed, row.LastPollStatus)
			require.Contains(t, row.LastPollMessage, "“日常报销”：读不到审批 S-I1_I1")
		})
	}
}

func TestPollStopsWithoutAConnection(t *testing.T) {
	t.Run("a wrong app secret", func(t *testing.T) {
		f := newPollFixture(t)
		f.feishu.noToken = true
		f.round()
		require.NotNil(t, f.flowRow(expenseFlow).HoldUntil)
		require.Empty(t, f.tasks())
	})
	t.Run("no permission", func(t *testing.T) {
		f := newPollFixture(t)
		f.addForm(PurposeExpense, "A-2", "差旅报销", ready(t))
		f.feishu.fail["A-1"] = `{"code":99991672,"msg":"Access denied"}`
		f.round()
		require.NotNil(t, f.flowRow(expenseFlow).HoldUntil)
		require.NotContains(t, f.feishu.takeCalls(), "list A-2")
	})
	t.Run("no approval number field", func(t *testing.T) {
		f := newPollFixture(t)
		require.NoError(t, f.db.Model(&integrationModel.KingdeeLingxingConfig{}).Where("system_type = ?", integrationModel.SystemTypeKingdee).Update("extra_config_json", "{}").Error)
		f.round()
		require.Contains(t, f.flowRow(expenseFlow).HoldReason, "飞书审批编号字段")
		require.Empty(t, f.feishu.takeCalls())
	})
}

func TestPollWithoutForms(t *testing.T) {
	f := newPollFixture(t)
	require.NoError(t, f.db.Model(&integrationModel.HubApprovalForm{}).Where("1 = 1").Updates(map[string]any{"enabled": false, "start_at": nil}).Error)
	f.poll()
	require.Empty(t, f.feishu.takeCalls())
	require.Empty(t, f.tasks())
}

func TestFlowsAreOffAtFirst(t *testing.T) {
	require.Len(t, Flows(), 2)
	for i, flow := range Flows() {
		require.Equal(t, documentFlows[i].name, flow.Name)
		require.NotNil(t, flow.Poll)
		require.Equal(t, 10*time.Minute, flow.Interval)
		require.Len(t, flow.Steps, 1)
		require.Equal(t, "create", flow.Steps[0].Name)
	}
}
