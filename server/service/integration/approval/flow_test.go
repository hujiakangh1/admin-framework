package approval

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	expenseDocument = "ER_ExpReimbursement"
	paymentDocument = "CN_PAYAPPLY"
)

// requireSucceeded checks the task and that there is exactly one document.
func (f *flowFixture) requireSucceeded(task integrationModel.HubTask, form string) document {
	f.t.Helper()
	require.Equal(f.t, integrationModel.HubStatusSuccess, task.Status, task.LastErrorMessage)
	documents := f.documents(form)
	require.Len(f.t, documents, 1)
	require.Equal(f.t, task.BizKey, documents[0].externalNo)
	var links []integrationModel.HubDocLink
	require.NoError(f.t, f.db.Where("task_id = ?", task.ID).Find(&links).Error)
	require.Len(f.t, links, 1)
	require.Equal(f.t,
		[]string{task.BizKey, integrationModel.SystemTypeKingdee, form, documents[0].id, documents[0].number},
		[]string{links[0].SourceNo, links[0].TargetSystem, links[0].TargetType, links[0].TargetID, links[0].TargetNo})
	return documents[0]
}

// valueAt reads a value of the saved document by its key, as text.
func valueAt(t *testing.T, model map[string]any, key string) string {
	t.Helper()
	if rest, ok := strings.CutPrefix(key, groupKey+"."); ok {
		group, isGroup := model[groupKey].(map[string]any)
		require.True(t, isGroup, key)
		model, key = group, rest
	}
	name, property, nested := strings.Cut(key, ".")
	value := model[name]
	if nested {
		data, ok := value.(map[string]any)
		require.True(t, ok, key)
		value = data[property]
	}
	if text, ok := value.(string); ok {
		return text
	}
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}

// The trial promises what the flow writes.
func (f *flowFixture) requireSameAsTrial(d document, approvalCode, instanceCode, entryKey string) {
	f.t.Helper()
	trial, err := RunTrial(f.t.Context(), f.db, TrialRequest{ApprovalCode: approvalCode, InstanceCode: instanceCode, Config: f.formOf(approvalCode).Config})
	require.NoError(f.t, err)
	require.Empty(f.t, trial.Problems)
	require.NotEmpty(f.t, trial.Lines)
	for _, line := range trial.Lines {
		model := d.model
		if line.Row > 0 {
			rows, ok := d.model[entryKey].([]any)
			require.True(f.t, ok)
			model, ok = rows[line.Row-1].(map[string]any)
			require.True(f.t, ok)
		}
		require.Equal(f.t, line.Value, valueAt(f.t, model, line.Key), line.Key)
	}
}

func TestCreateExpense(t *testing.T) {
	f := newFlowFixture(t)
	task := f.expense("I1")
	require.Equal(t, "S-I1_I1", task.BizKey)
	saved := f.requireSucceeded(task, expenseDocument)
	require.Equal(t, []string{"LoginByAppSecret", "ExecuteBillQuery", "Save"}, slices.Compact(f.books.services))
	require.Len(t, f.books.saves, 1)
	require.Equal(t, false, f.books.saves[0]["IsAutoSubmitAndAudit"])
	require.Equal(t, []string{"success"}, f.history(task.ID))
	f.requireSameAsTrial(saved, "A-1", "I1", "FEntity")
}

func TestCreatePayment(t *testing.T) {
	f := newFlowFixture(t)
	f.enqueue(1, task{ApprovalCode: "P-1", InstanceCode: "I2"}, 1)
	f.round()
	saved := f.requireSucceeded(f.task("I2"), paymentDocument)
	require.Empty(t, f.documents(expenseDocument))
	f.requireSameAsTrial(saved, "P-1", "I2", "FPAYAPPLYENTRY")
}

func TestCreateOnlyOnce(t *testing.T) {
	t.Run("the reply to the save is lost", func(t *testing.T) {
		f := newFlowFixture(t)
		f.books.change(func() { f.books.loseReply = true })
		f.requireSucceeded(f.expense("I1"), expenseDocument)
	})
	t.Run("the link cannot be saved", func(t *testing.T) {
		f := newFlowFixture(t)
		mend := f.breakTable("hub_doc_links")
		task := f.expense("I1")
		require.Equal(t, integrationModel.HubStatusRetrying, task.Status)
		require.Len(t, f.documents(expenseDocument), 1)
		mend()
		f.round()
		f.requireSucceeded(f.task("I1"), expenseDocument)
	})
	// Telling a person that there is no document would make them enter another.
	for name, change := range map[string]func(f *flowFixture){
		"the link cannot be saved, then the start moves": func(f *flowFixture) {
			later := flowStart.AddDate(0, 0, 2)
			f.switchForm(f.formOf("A-1").ID, true, &later)
		},
		"the link cannot be saved, then the form changes": func(f *flowFixture) {
			f.edit("I1", func(q *request) { q.widgets = q.widgets[1:] })
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFlowFixture(t)
			mend := f.breakTable("hub_doc_links")
			f.expense("I1")
			mend()
			change(f)
			f.round()
			f.requireSucceeded(f.task("I1"), expenseDocument)
		})
	}
	t.Run("the task runs again", func(t *testing.T) {
		f := newFlowFixture(t)
		f.expense("I1")
		f.enqueue(0, task{ApprovalCode: "A-1", InstanceCode: "I1"}, 2)
		f.round()
		again := f.task("I1")
		require.EqualValues(t, 2, again.SourceVersion)
		f.requireSucceeded(again, expenseDocument)
		require.Len(t, f.books.saves, 1)
	})
}

func TestCreateSkipsAndStops(t *testing.T) {
	for name, test := range map[string]struct {
		change       func(f *flowFixture, q *request)
		in           *task
		status, code string
		message      string // of the last log line
	}{
		"reverted, says the poll": {
			in:     &task{ApprovalCode: "A-1", InstanceCode: "I1", Reverted: true},
			status: "success", message: "审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理",
		},
		"no form": {
			in:     &task{ApprovalCode: "A-9", InstanceCode: "I1"},
			status: "manual", code: "form_missing", message: "“审批表单”里没有这张审批所属的表单（审批定义代码 A-9）",
		},
		"a request to revert": {
			change: func(_ *flowFixture, q *request) { q.revertedCode = "I0" },
			status: "success", message: "这是一张撤销申请，不生成单据",
		},
		"reverted": {
			change: func(_ *flowFixture, q *request) { q.reverted = true },
			status: "success", message: "审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理",
		},
		"canceled": {
			change: func(_ *flowFixture, q *request) { q.status = "CANCELED" },
			status: "success", message: "审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理",
		},
		"pending": {
			change: func(_ *flowFixture, q *request) { q.status = "PENDING" },
			status: "retrying", code: "waiting", message: "飞书审批详情还不是“已通过”",
		},
		"a changed request": {
			change: func(_ *flowFixture, q *request) { q.modifiedCode = "I0" },
			status: "manual", code: "approval_modified", message: "这张审批修改了一张已通过的审批（飞书实例 I0），原审批可能已生成单据。请在金蝶核对并手工处理，再点“忽略”",
		},
		"no end time": {
			change: func(_ *flowFixture, q *request) { q.ended = time.Time{} },
			status: "manual", code: "end_time_missing", message: "飞书没有给出这张审批的通过时间，不知道是否在起始时间之后。请在金蝶手工录入，再点“忽略”",
		},
		"before the start": {
			change: func(f *flowFixture, _ *request) {
				later := flowStart.AddDate(0, 0, 2)
				f.switchForm(f.formOf("A-1").ID, true, &later)
			},
			status: "manual", code: "before_start", message: "审批在表单的起始时间之前通过，不会自动生成单据。请在金蝶核对，没有录过的手工录入，再点“忽略”",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFlowFixture(t)
			if test.change != nil {
				test.change(f, f.feishu.requests[0])
			}
			in := task{ApprovalCode: "A-1", InstanceCode: "I1"}
			if test.in != nil {
				in = *test.in
			}
			f.enqueue(0, in, 1)
			f.round()
			got := f.task("I1")
			require.Equal(t, []string{test.status, test.code}, []string{got.Status, got.LastErrorCode}, got.LastErrorMessage)
			history := f.history(got.ID)
			require.Len(t, history, 1)
			_, message, _ := strings.Cut(history[0], ": ")
			require.Equal(t, test.message, message)
			require.Empty(t, f.books.saves)
			require.Zero(t, f.logs.FilterMessage("流程步骤出错").Len())
		})
	}
}

// Without a start time, nobody has said that the form may create documents.
func TestCreateNeedsAStartTime(t *testing.T) {
	f := newFlowFixture(t)
	require.NoError(t, f.db.Model(&integrationModel.HubApprovalForm{}).Where("approval_code = ?", "A-1").Update("start_at", nil).Error)
	require.Equal(t, "before_start", f.expense("I1").LastErrorCode)
	require.Empty(t, f.books.saves)
}

func TestLateDetailIsNotLost(t *testing.T) {
	f := newFlowFixture(t)
	f.edit("I1", func(q *request) { q.status = "PENDING" })
	require.Equal(t, integrationModel.HubStatusRetrying, f.expense("I1").Status)
	f.edit("I1", func(q *request) { q.status = "APPROVED" })
	f.round()
	f.requireSucceeded(f.task("I1"), expenseDocument)
}

func TestRevertedAfterCreation(t *testing.T) {
	f := newFlowFixture(t)
	number := f.requireSucceeded(f.expense("I1"), expenseDocument).number
	f.edit("I1", func(q *request) { q.reverted = true })
	f.enqueue(0, task{ApprovalCode: "A-1", InstanceCode: "I1", Reverted: true}, 2)
	f.round()
	got := f.task("I1")
	require.Equal(t, []string{"manual", "approval_reverted"}, []string{got.Status, got.LastErrorCode})
	require.Equal(t, "审批已撤销，但金蝶里已有单据 "+number+"，请在金蝶处理后点“重试”或“忽略”", got.LastErrorMessage)
	f.retry(got.ID)
	require.Equal(t, "approval_reverted", f.task("I1").LastErrorCode, "the document is still there")

	f.books.change(func() { f.books.documents[expenseDocument] = nil })
	f.retry(got.ID)
	require.Equal(t, integrationModel.HubStatusSuccess, f.task("I1").Status)
	history := f.history(got.ID)
	require.Equal(t, "success: 审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理", history[len(history)-1])
	require.Len(t, f.books.saves, 1)
}

// When Kingdee cannot be asked, it is not known whether there is a document.
func TestRevertWaitsForKingdee(t *testing.T) {
	f := newFlowFixture(t)
	f.expense("I1")
	f.books.change(func() { f.books.offline = true })
	f.enqueue(0, task{ApprovalCode: "A-1", InstanceCode: "I1", Reverted: true}, 2)
	f.round()
	require.NotContains(t, []string{"success", "manual"}, f.task("I1").Status)
	f.books.change(func() { f.books.offline = false })
	f.round()
	require.Equal(t, "approval_reverted", f.task("I1").LastErrorCode)
}

func TestProblemsGoToAPerson(t *testing.T) {
	t.Run("a mapping is added", func(t *testing.T) {
		f := newFlowFixture(t)
		f.books.rows["BD_Expense"] = ""
		got := f.expense("I1")
		require.Equal(t, []string{"manual", "mapping_missing"}, []string{got.Status, got.LastErrorCode})
		require.Contains(t, got.LastErrorMessage, "在“基础资料映射”中新增：类型 费用项目，来源系统 飞书，来源编码 差旅费")
		require.Empty(t, f.books.saves)
		addMapping(t, f.db, KindExpenseItem, "差旅费", "6699", true)
		f.retry(got.ID)
		saved := f.requireSucceeded(f.task("I1"), expenseDocument)
		require.Equal(t, "6699", valueAt(t, saved.model["FEntity"].([]any)[0].(map[string]any), "FExpID.FNumber"))
	})
	t.Run("several problems", func(t *testing.T) {
		f := newFlowFixture(t)
		f.books.rows["BD_Expense"], f.books.rows["BD_NEWSTAFF"] = "", ""
		f.edit("I1", func(q *request) { q.widgets[1] = strings.Replace(totalWidget, "300.5", "301", 1) })
		got := f.expense("I1")
		require.Equal(t, []string{"manual", "department_missing"}, []string{got.Status, got.LastErrorCode})
		require.Regexp(t, `^共 3 个问题：1\. 员工 E001 .+；2\. .+差旅费.+；3\. .+$`, got.LastErrorMessage)
	})
	t.Run("Kingdee refuses", func(t *testing.T) {
		f := newFlowFixture(t)
		f.books.change(func() { f.books.refuse = "费用项目已禁用" })
		got := f.expense("I1")
		require.Equal(t, integrationModel.HubStatusManual, got.Status)
		require.Contains(t, got.LastErrorMessage, "费用项目已禁用")
		f.books.change(func() { f.books.refuse = "" })
		f.retry(got.ID)
		f.requireSucceeded(f.task("I1"), expenseDocument)
	})
	t.Run("the form is changed", func(t *testing.T) {
		f := newFlowFixture(t)
		f.edit("I1", func(q *request) { q.widgets = q.widgets[1:] })
		got := f.expense("I1")
		require.Equal(t, []string{"manual", "field_changed"}, []string{got.Status, got.LastErrorCode})
		form := f.formOf("A-1")
		reason := &form.Config.Fields[form.Config.index(t, "FCausa", false)]
		reason.Source, reason.Value = SourceFixed, "飞书报销"
		_, err := SaveForm(f.db, form, 1)
		require.NoError(t, err)
		f.retry(got.ID)
		saved := f.requireSucceeded(f.task("I1"), expenseDocument)
		require.Equal(t, "飞书报销", saved.model["FCausa"])
	})
	t.Run("Feishu does not know it", func(t *testing.T) {
		f := newFlowFixture(t)
		got := f.expense("I7")
		require.Equal(t, []string{"manual", "rejected:1390003"}, []string{got.Status, got.LastErrorCode})
	})
}

func TestConnectionProblemsPauseTheFlow(t *testing.T) {
	requirePaused := func(f *flowFixture, reason string) {
		f.t.Helper()
		got := f.expense("I1")
		require.Equal(f.t, []any{"pending", 0}, []any{got.Status, got.Attempts}, got.LastErrorMessage)
		row := f.flowRow("feishu_expense")
		require.NotNil(f.t, row.HoldUntil)
		require.Contains(f.t, row.HoldReason, reason)
		require.Empty(f.t, f.books.saves)
	}
	t.Run("no approval number field", func(t *testing.T) {
		f := newFlowFixture(t)
		require.NoError(t, f.db.Model(&integrationModel.KingdeeLingxingConfig{}).Where("system_type = ?", integrationModel.SystemTypeKingdee).Update("extra_config_json", "{}").Error)
		requirePaused(f, "飞书审批编号字段")
		require.Empty(t, f.feishu.calls)
	})
	t.Run("wrong app secret", func(t *testing.T) {
		f := newFlowFixture(t)
		f.feishu.mu.Lock()
		f.feishu.noToken = true
		f.feishu.mu.Unlock()
		requirePaused(f, "10014")
	})
	t.Run("no Feishu connection", func(t *testing.T) {
		f := newFlowFixture(t)
		require.NoError(t, f.db.Where("system_type = ?", integrationModel.SystemTypeFeishu).Delete(&integrationModel.KingdeeLingxingConfig{}).Error)
		requirePaused(f, "no active default connection for feishu")
	})
}

func TestTasksHoldNoPrivateData(t *testing.T) {
	const reason, amount, account = "PRIVATEREASON", "76543.21", "6222000011112222"
	f := newFlowFixture(t)
	ended := flowStart.AddDate(0, 0, 1)
	secret := func(code, kind, total string) {
		f.addRequest(&request{form: "A-1", code: code, serial: "S-" + code, ended: ended, widgets: []string{
			`{"id":"w1","name":"报销事由","type":"textarea","value":"` + reason + " " + account + `"}`,
			`{"id":"w2","name":"总金额","type":"formula","value":` + total + `}`,
			`{"id":"w9","name":"收款账户","type":"account","value":{"no":"` + account + `"}}`,
			table(row(kind, amount)),
		}})
	}
	secret("I3", "差旅费", amount)
	secret("I4", "培训费", amount)
	secret("I5", "差旅费", "1")
	require.Equal(t, "success", f.expense("I3").Status)
	f.enqueue(0, task{ApprovalCode: "A-1", InstanceCode: "I3", Reverted: true}, 2)
	require.Equal(t, "mapping_missing", f.expense("I4").LastErrorCode)
	require.Equal(t, "total_mismatch", f.expense("I5").LastErrorCode)
	require.Equal(t, "approval_reverted", f.task("I3").LastErrorCode)
	saved, err := json.Marshal(f.documents(expenseDocument)[0].model)
	require.NoError(t, err)
	require.Contains(t, string(saved), reason, "the test must be able to find it")

	for _, table := range []string{"hub_tasks", "hub_task_logs", "hub_doc_links", "hub_flows"} {
		var rows []map[string]any
		require.NoError(t, f.db.Session(&gorm.Session{}).Table(table).Find(&rows).Error)
		require.NotEmpty(t, rows, table)
		text, err := json.Marshal(rows)
		require.NoError(t, err)
		for _, private := range []string{reason, amount, account} {
			require.NotContains(t, string(text), private, table)
		}
	}
	for _, entry := range f.logs.All() {
		text := entry.Message
		for _, field := range entry.Context {
			text += " " + field.String
			if err, ok := field.Interface.(error); ok {
				text += err.Error()
			}
		}
		for _, private := range []string{reason, amount, account} {
			require.NotContains(t, text, private)
		}
	}
}

// The flow would not create a document for them either.
func TestTrialRefusesRevertsAndChanges(t *testing.T) {
	r := newRemote(t)
	good := r.feishu["instances/I1"]
	for _, field := range []string{"reverted_instance_code", "modified_instance_code"} {
		r.feishu["instances/I1"] = strings.Replace(good, `"status"`, `"`+field+`":"I0","status"`, 1)
		_, err := r.trial(expense(t))
		var shown *ReadError
		require.ErrorAs(t, err, &shown, field)
		require.Equal(t, "这张审批是撤销申请，或修改了另一张审批，不会自动生成单据，请换一张", shown.Error())
	}
}
