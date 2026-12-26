package approval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

// fakeBase knows the names in codes and counts the lookups.
type fakeBase struct {
	codes map[string]string
	fail  error
	calls []string
}

func (b *fakeBase) find(kind, name string) (string, *Problem, error) {
	b.calls = append(b.calls, kind+" "+name)
	if b.fail != nil {
		return "", nil, b.fail
	}
	if code := b.codes[name]; code != "" {
		return code, nil, nil
	}
	return "", &Problem{Code: kind + "_missing", Message: "缺少 " + name}, nil
}

func (b *fakeBase) Employee(_ context.Context, openID string) (string, *Problem, error) {
	return b.find("employee", openID)
}

func (b *fakeBase) PostedDepartment(_ context.Context, code string) (string, *Problem, error) {
	return b.find("posted", code)
}

func (b *fakeBase) Department(_ context.Context, id string) (string, string, *Problem, error) {
	code, problem, err := b.find("department", id)
	return code, "部门" + id, problem, err
}

func (b *fakeBase) Named(_ context.Context, kind, name string) (string, *Problem, error) {
	return b.find(kind, name)
}

func newBase() *fakeBase {
	return &fakeBase{codes: map[string]string{"ou_1": "E001", "ou_2": "E002", "E001": "D01", "E002": "D02", "od-1": "D09", "差旅费": "6601", "招待费": "6602", "甲公司": "S01"}}
}

const cny = `,"ext":{"currency":"CNY"}`

func widgets(t *testing.T, items ...string) []feishu.Widget {
	t.Helper()
	var list []feishu.Widget
	require.NoError(t, json.Unmarshal([]byte("["+strings.Join(items, ",")+"]"), &list))
	return list
}

// table is the detail table w4 with these rows.
func table(rows ...string) string {
	return `{"id":"w4","name":"费用明细","type":"fieldList","value":[` + strings.Join(rows, ",") + `]}`
}

func row(kind, amount string) string {
	return fmt.Sprintf(`[{"id":"w5","type":"radioV2","value":"%s"},{"id":"w6","type":"amount","value":%s%s}]`, kind, amount, cny)
}

func instance(t *testing.T, items ...string) feishu.Instance {
	return feishu.Instance{
		Code: "I1", ApprovalCode: "A-1", SerialNumber: "202612250001", Status: "APPROVED", ApplicantOpenID: "ou_1",
		EndedAt: time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC), Widgets: widgets(t, items...),
	}
}

const (
	reasonWidget = `{"id":"w1","name":"报销事由","type":"textarea","value":" 出差 "}`
	totalWidget  = `{"id":"w2","name":"总金额","type":"formula","value":300.5}`
)

// expense is the preset with every field filled in.
func expense(t *testing.T) Config {
	_, config := preset(t, PurposeExpense)
	config.DetailWidget, config.TotalWidget, config.DetailAmount = "w4", "w2", "w6"
	config.WidgetNames = map[string]string{"w1": "报销事由", "w2": "总金额", "w4": "费用明细", "w5": "费用类型", "w6": "金额"}
	for i, value := range map[string]string{
		"FOrgID.FNumber": "100", "FExpenseOrgId.FNumber": "100", "FPayOrgId.FNumber": "101", "FCausa": "w1",
	} {
		config.Fields[config.index(t, i, false)].Value = value
	}
	config.set(t, "FExpID.FNumber", SourceWidget, "w5")
	for _, key := range []string{"FExpenseAmount", "FExpSubmitAmount", "FReqSubmitAmount"} {
		config.set(t, key, SourceWidget, "w6")
	}
	return config
}

// set changes an entry field.
func (c Config) set(t *testing.T, key, source, value string) *Field {
	t.Helper()
	field := &c.Fields[c.index(t, key, true)]
	field.Source, field.Value = source, value
	return field
}

// single has only one entry field, which reads the widget "x" of the main form.
func single(kind string, required bool) Config {
	key := "FValue"
	if kindRules[kind].baseData {
		key += ".FNumber"
	}
	return Config{EntryKey: "FEntity", WidgetNames: map[string]string{"x": "栏位甲"}, Fields: []Field{{Key: key, Title: "字段甲", Kind: kind, Entry: true, Required: required, Source: SourceWidget, Value: "x"}}}
}

func convert(t *testing.T, config Config, in feishu.Instance) Result {
	t.Helper()
	require.NoError(t, config.Validate())
	result, err := Convert(context.Background(), config, in, newBase())
	require.NoError(t, err)
	if len(result.Problems) > 0 {
		require.Nil(t, result.Model)
	}
	return result
}

// convertOne returns the value of the only field, or its only problem.
func convertOne(t *testing.T, kind, widget string) (string, Problem) {
	t.Helper()
	result := convert(t, single(kind, true), instance(t, `{"id":"x","name":"栏位甲",`+widget+`}`))
	if len(result.Problems) > 0 {
		require.Len(t, result.Problems, 1)
		require.Empty(t, result.Lines)
		return "", result.Problems[0]
	}
	require.Len(t, result.Lines, 1)
	return result.Lines[0].Value, Problem{}
}

func problemCodes(problems []Problem) []string {
	var codes []string
	for _, problem := range problems {
		codes = append(codes, problem.Code)
	}
	return codes
}

func TestConvertExpense(t *testing.T) {
	result := convert(t, expense(t), instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), row("招待费", "200.50"))))
	require.Empty(t, result.Problems)
	model, err := json.Marshal(result.Model)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"FDate":"2026-12-25","FProposerID":{"FSTAFFNUMBER":"E001"},"FRequestDeptID":{"FNumber":"D01"},
		"FOrgID":{"FNumber":"100"},"FExpenseOrgId":{"FNumber":"100"},"FExpenseDeptID":{"FNumber":"D01"},"FPayOrgId":{"FNumber":"101"},
		"FCurrencyID":{"FNumber":"PRE001"},"FCONTACTUNITTYPE":"BD_Empinfo","FCONTACTUNIT":{"FNumber":"E001"},"FRequestType":"1","FCausa":"出差",
		"FEntity":[
			{"FExpID":{"FNumber":"6601"},"FExpenseAmount":100,"FExpSubmitAmount":100,"FReqSubmitAmount":100},
			{"FExpID":{"FNumber":"6602"},"FExpenseAmount":200.5,"FExpSubmitAmount":200.5,"FReqSubmitAmount":200.5}
		]}`, string(model))
	require.Contains(t, string(model), `"FExpenseAmount":200.50`)
	require.Equal(t, Line{Row: 0, Key: "FDate", Title: "申请日期", Value: "2026-12-25"}, result.Lines[0])
	require.Equal(t, []Line{
		{Row: 1, Key: "FExpID.FNumber", Title: "费用项目", Value: "6601", From: "差旅费"},
		{Row: 1, Key: "FExpenseAmount", Title: "费用金额", Value: "100.00"},
	}, result.Lines[12:14])
	require.Equal(t, 2, result.Lines[16].Row)
}

func TestConvertWithoutADetailTable(t *testing.T) {
	config := expense(t)
	config.DetailWidget = ""
	in := instance(t, reasonWidget, totalWidget, `{"id":"w5","type":"radioV2","value":"差旅费"}`, `{"id":"w6","type":"amount","value":300.5`+cny+`}`)
	result := convert(t, config, in)
	require.Empty(t, result.Problems)
	require.Equal(t, []map[string]any{{
		"FExpID": map[string]any{"FNumber": "6601"}, "FExpenseAmount": json.Number("300.50"),
		"FExpSubmitAmount": json.Number("300.50"), "FReqSubmitAmount": json.Number("300.50"),
	}}, result.Model["FEntity"])
}

func TestConvertAmounts(t *testing.T) {
	for raw, want := range map[string]string{
		"1234.5678": "1234.57", `"88"`: "88.00", "1.0E7": "10000000.00", "33.333333": "33.33", "33.335": "33.34",
		"-5": "-5.00", "-0.005": "-0.01", "0": "0.00", "0.07": "0.07", "-0.4": "-0.40",
	} {
		got, problem := convertOne(t, KindAmount, `"type":"number","value":`+raw)
		require.Empty(t, problem, raw)
		require.Equal(t, want, got, raw)
	}
	for _, raw := range []string{`"abc777"`, `{"a":777}`, "777e400", `"1,777"`, "777e30", "[777]"} {
		_, problem := convertOne(t, KindAmount, `"type":"number","value":`+raw)
		require.Equal(t, "value_invalid", problem.Code, raw)
		require.NotContains(t, problem.Message, "777")
	}
}

func TestConvertDates(t *testing.T) {
	got, _ := convertOne(t, KindDate, `"type":"date","value":"2019-10-01T20:00:00Z"`)
	require.Equal(t, "2019-10-02", got)
	got, _ = convertOne(t, KindDate, `"type":"date","value":"2019-10-01T00:00:00+08:00"`)
	require.Equal(t, "2019-10-01", got)
	_, problem := convertOne(t, KindDate, `"type":"date","value":"昨天"`)
	require.Equal(t, Problem{Code: "value_invalid", Message: "“栏位甲”的内容不能用于“字段甲”"}, problem)
}

func TestConvertTexts(t *testing.T) {
	for widget, want := range map[string]string{
		`"type":"input","value":"  甲  "`:                                 "甲",
		`"type":"radio","value":"选项一"`:                                   "选项一",
		`"type":"checkboxV2","value":["一","二"]`:                          "一、二",
		`"type":"date","value":"2019-10-01T08:00:00+08:00"`:              "2019-10-01",
		`"type":"number","value":1.25`:                                   "1.25",
		`"type":"formula","value":1.0E7`:                                 "10000000",
		`"type":"amount","value":300.5,"ext":{"currency":"CNY"}`:         "300.5",
		`"type":"address","value":"China/Beijing/Beijing/Chaoyang Qu/a"`: "China/Beijing/Beijing/Chaoyang Qu/a",
	} {
		got, problem := convertOne(t, KindText, widget)
		require.Empty(t, problem, widget)
		require.Equal(t, want, got, widget)
	}
	_, problem := convertOne(t, KindText, `"type":"input","value":{"a":1}`)
	require.Equal(t, "value_invalid", problem.Code)
}

// Feishu may send a number as a double, which keeps about 15 digits. A bank
// account in a number widget must not reach Kingdee with other digits.
func TestConvertRefusesLongNumbersAsText(t *testing.T) {
	for _, kind := range []string{"number", "formula"} {
		for _, value := range []string{"6.2220212345678899E18", "6222021234567889900", `"6222021234567889900"`, "-1E15", "1000000000000000.5"} {
			_, problem := convertOne(t, KindText, `"type":"`+kind+`","value":`+value)
			require.Equal(t, Problem{Code: "value_invalid", Message: "“栏位甲”超过 15 位，数字栏位会丢失后面的数字，请在飞书改用文本栏位"}, problem, value)
		}
		got, _ := convertOne(t, KindText, `"type":"`+kind+`","value":999999999999999`)
		require.Equal(t, "999999999999999", got)
	}
	for _, value := range []string{"6.2220212345678899E18", "6222021234567889900"} {
		_, problem := convertOne(t, KindAmount, `"type":"number","value":`+value)
		require.Equal(t, "value_invalid", problem.Code)
	}
}

func TestConvertCurrency(t *testing.T) {
	for _, extra := range []string{`"currency":"CNY"`, `"ext":{"currency":"CNY"}`, `"ext":"{\"currency\":\"CNY\"}"`, `"currency":"","ext":{"currency":"CNY"}`} {
		_, problem := convertOne(t, KindAmount, `"type":"amount","value":1,`+extra)
		require.Empty(t, problem, extra)
	}
	_, problem := convertOne(t, KindAmount, `"type":"amount","value":1,"ext":{"isCapital":true,"capitalValue":"private"}`)
	require.Equal(t, Problem{Code: "currency", Message: "读不出币种：“栏位甲”，currency 的结构是 空，ext 的结构是 {capitalValue,isCapital}"}, problem)
	_, problem = convertOne(t, KindAmount, `"type":"amount","value":1,"currency":{"code":"private"}`)
	require.Equal(t, Problem{Code: "currency", Message: "读不出币种：“栏位甲”，currency 的结构是 {code}，ext 的结构是 空"}, problem)

	usd := `[{"id":"w5","type":"radioV2","value":"差旅费"},{"id":"w6","type":"amount","value":200.5,"currency":"USD"}]`
	result := convert(t, expense(t), instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), usd)))
	require.Equal(t, []Problem{{Code: "currency", Message: "第 2 行“金额”不是人民币（USD）"}}, result.Problems)

	// Without a type nobody knows whether there is a currency to check.
	_, problem = convertOne(t, KindAmount, `"value":300,"currency":"USD"`)
	require.Equal(t, "field_changed", problem.Code)
	untyped := instance(t, reasonWidget, `{"id":"w2","value":300.5,"currency":"USD"}`, table(row("差旅费", "300.5")))
	require.Equal(t, []string{"field_changed"}, problemCodes(convert(t, expense(t), untyped).Problems))

	unused := `{"id":"w9","type":"amount","value":5,"currency":"USD"}`
	require.Empty(t, convert(t, expense(t), instance(t, reasonWidget, totalWidget, unused, table(row("差旅费", "300.5")))).Problems)
}

// Every row would get the whole amount, and the total check of the form cannot
// notice it. One row is refused as well, so that a trial with it reveals this.
func TestConvertRefusesMainFormAmountsInRows(t *testing.T) {
	config := expense(t)
	config.set(t, "FExpenseAmount", SourceWidget, "w2")
	for _, rows := range []string{table(row("差旅费", "100"), row("差旅费", "200.5")), table(row("差旅费", "300.5"))} {
		result := convert(t, config, instance(t, reasonWidget, totalWidget, rows))
		require.Equal(t, []Problem{{Code: "amount_repeated", Message: "“费用金额”取的是主表的“总金额”，每一行明细都会写入同一个金额，请改选明细里的金额栏位"}}, result.Problems)
	}
	// Other fields may repeat, such as one expense type for the whole form.
	config = expense(t)
	config.set(t, "FRemark", SourceWidget, "w1")
	require.Empty(t, convert(t, config, instance(t, reasonWidget, totalWidget, table(row("差旅费", "300.5")))).Problems)

	config = expense(t)
	config.DetailAmount = "w2"
	result := convert(t, config, instance(t, reasonWidget, totalWidget, table(row("差旅费", "1"))))
	require.Equal(t, []string{"field_changed"}, problemCodes(result.Problems))
}

func TestConvertChecksTheTotal(t *testing.T) {
	total := func(value string) feishu.Instance {
		return instance(t, reasonWidget, `{"id":"w2","type":"amount","value":`+value+cny+`}`, table(row("差旅费", "0.1"), row("差旅费", "0.1"), row("差旅费", "0.1")))
	}
	require.Empty(t, convert(t, expense(t), total("0.3")).Problems)
	result := convert(t, expense(t), total("777.31"))
	require.Equal(t, []Problem{{Code: "total_mismatch", Message: "“总金额”与明细“金额”的合计不一致"}}, result.Problems)

	config := expense(t)
	config.DetailAmount = ""
	require.Empty(t, convert(t, config, total("777.31")).Problems)

	foreign := instance(t, reasonWidget, `{"id":"w2","type":"amount","value":300.5,"currency":"USD"}`, table(row("差旅费", "300.5")))
	require.Equal(t, []string{"currency"}, problemCodes(convert(t, expense(t), foreign).Problems))
	empty := instance(t, reasonWidget, `{"id":"w2","type":"amount","value":null}`, table(row("差旅费", "300.5")))
	require.Equal(t, []Problem{{Code: "value_missing", Message: "“总金额”是空的，不能核对合计"}}, convert(t, expense(t), empty).Problems)
}

func TestConvertEmptyValues(t *testing.T) {
	for _, value := range []string{``, `,"value":null`, `,"value":""`, `,"value":"  "`, `,"value":[]`} {
		for kind, widget := range map[string]string{KindText: "input", KindAmount: "amount", KindDate: "date", KindSupplier: "radioV2", KindEmployee: "contact", KindDepartment: "department"} {
			in := instance(t, `{"id":"x","type":"`+widget+`"`+value+`}`)
			require.Equal(t, []Problem{{Code: "value_missing", Message: "“栏位甲”是空的，但“字段甲”必填"}}, convert(t, single(kind, true), in).Problems, kind+value)
			result := convert(t, single(kind, false), in)
			require.Empty(t, result.Problems)
			require.Equal(t, map[string]any{"FEntity": []map[string]any{{}}}, result.Model)
		}
	}

	noKind := `[{"id":"w5","type":"radioV2","value":""},{"id":"w6","type":"amount","value":200.5` + cny + `}]`
	result := convert(t, expense(t), instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), noKind)))
	require.Equal(t, []Problem{{Code: "value_missing", Message: "第 2 行“费用类型”是空的，但“费用项目”必填"}}, result.Problems)

	config := expense(t)
	config.Fields[config.index(t, "FOrgID.FNumber", false)].Value = " "
	config.set(t, "FExpID.FNumber", SourceNone, "")
	result = convert(t, config, instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), row("差旅费", "200.5"))))
	require.Equal(t, []Problem{{Code: "not_configured", Message: "“申请组织”必填，还没有配置"}, {Code: "not_configured", Message: "“费用项目”必填，还没有配置"}}, result.Problems)

	for _, rows := range []string{`[]`, `null`, `""`} {
		in := instance(t, reasonWidget, totalWidget, `{"id":"w4","type":"fieldList","value":`+rows+`}`)
		require.Equal(t, []Problem{{Code: "value_missing", Message: "“费用明细”一行都没有"}}, convert(t, expense(t), in).Problems, rows)
	}

	in := instance(t, reasonWidget, totalWidget, table(row("差旅费", "300.5")))
	in.EndedAt, in.SerialNumber, in.ApplicantOpenID = time.Time{}, "", ""
	config = expense(t)
	reason := &config.Fields[config.index(t, "FCausa", false)]
	reason.Source, reason.Value = SourceApproval, InfoSerial
	require.Equal(t, []Problem{
		{Code: "value_missing", Message: "审批没有通过日期，但“申请日期”必填"},
		{Code: "value_missing", Message: "审批没有发起人，但“申请人”必填"},
		{Code: "value_missing", Message: "审批没有发起人，但“申请部门”必填"},
		{Code: "value_missing", Message: "审批没有发起人，但“费用承担部门”必填"},
		{Code: "value_missing", Message: "审批没有发起人，但“往来单位”必填"},
		{Code: "value_missing", Message: "审批没有审批编号，但“事由”必填"},
	}, convert(t, config, in).Problems)
}

func TestConvertChangedForm(t *testing.T) {
	good := table(row("差旅费", "300.5"))
	result := convert(t, expense(t), instance(t, totalWidget, good))
	require.Equal(t, []Problem{{Code: "field_changed", Message: "飞书表单里没有“报销事由”了，请在“审批表单”中重新选择“事由”的来源"}}, result.Problems)

	config := expense(t)
	config.WidgetNames = nil
	require.Contains(t, convert(t, config, instance(t, totalWidget, good)).Problems[0].Message, "“w1”")

	// The remark is missing in one row, then in every row.
	config = expense(t)
	config.set(t, "FRemark", SourceWidget, "w7")
	config.WidgetNames["w7"] = "说明"
	remark := strings.TrimSuffix(row("差旅费", "200.5"), "]") + `,{"id":"w7","type":"input","value":"打车"}]`
	result = convert(t, config, instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), remark)))
	require.Empty(t, result.Problems)
	require.NotContains(t, result.Model["FEntity"].([]map[string]any)[0], "FRemark")
	require.Equal(t, "打车", result.Model["FEntity"].([]map[string]any)[1]["FRemark"])
	result = convert(t, config, instance(t, reasonWidget, totalWidget, table(row("差旅费", "100"), row("差旅费", "200.5"))))
	require.Equal(t, []string{"field_changed"}, problemCodes(result.Problems))

	require.Equal(t, []Problem{{Code: "field_changed", Message: "飞书表单里没有“费用明细”了，请在“审批表单”中重新选择明细表"}}, convert(t, expense(t), instance(t, reasonWidget, totalWidget)).Problems)

	_, problem := convertOne(t, KindText, `"type":"account","value":{"number":"6222private","name":"private"}`)
	require.Equal(t, Problem{Code: "field_changed", Message: "“栏位甲”的类型 account 不能用于“字段甲”，内容的结构是 {name,number}"}, problem)
	_, problem = convertOne(t, KindText, `"type":"account","value":"[{\"6222 private\":1,\"name\":\"private\"}]"`)
	require.Equal(t, "“栏位甲”的类型 account 不能用于“字段甲”，内容的结构是 [{?,name}]", problem.Message)
	_, problem = convertOne(t, KindText, `"type":"account","value":{"bank":{"code":"private","id":1},"tags":["private"],"name":"private"}`)
	require.Equal(t, "“栏位甲”的类型 account 不能用于“字段甲”，内容的结构是 {bank:{code,id},name,tags:[string]}", problem.Message)

	// A detail column cannot fill the header.
	config = expense(t)
	config.Fields[config.index(t, "FCausa", false)].Value = "w5"
	require.Equal(t, []string{"field_changed"}, problemCodes(convert(t, config, instance(t, reasonWidget, totalWidget, good)).Problems))
}

func TestConvertBaseData(t *testing.T) {
	got, _ := convertOne(t, KindEmployee, `"type":"contact","value":["u2"],"open_ids":["ou_2"]`)
	require.Equal(t, "E002", got)
	_, problem := convertOne(t, KindEmployee, `"type":"contact","value":["a","b"],"open_ids":["ou_1","ou_2"]`)
	require.Equal(t, Problem{Code: "value_invalid", Message: "“栏位甲”只能选一个，才能用于“字段甲”"}, problem)
	_, problem = convertOne(t, KindEmployee, `"type":"contact","value":["a"]`)
	require.Equal(t, "value_invalid", problem.Code)
	got, _ = convertOne(t, KindDepartment, `"type":"department","value":[{"open_id":"od-1"}]`)
	require.Equal(t, "D09", got)
	_, problem = convertOne(t, KindDepartment, `"type":"department","value":[{"open_id":"od-1"},{"open_id":"od-2"}]`)
	require.Equal(t, "value_invalid", problem.Code)
	_, problem = convertOne(t, KindDepartment, `"type":"department","value":[{"name":"x"}]`)
	require.Equal(t, "value_invalid", problem.Code)
	got, _ = convertOne(t, KindSupplier, `"type":"checkboxV2","value":["甲公司"]`)
	require.Equal(t, "S01", got)
	_, problem = convertOne(t, KindExpenseItem, `"type":"checkboxV2","value":["差旅费","招待费"]`)
	require.Equal(t, "value_invalid", problem.Code)

	base := newBase()
	delete(base.codes, "ou_1")
	result, err := Convert(context.Background(), expense(t), instance(t, reasonWidget, totalWidget, table(row("差旅费", "300.5"))), base)
	require.NoError(t, err)
	require.Equal(t, []string{"employee_missing"}, problemCodes(result.Problems))
	for _, call := range base.calls {
		require.NotContains(t, call, "posted")
	}
}

func TestConvertBool(t *testing.T) {
	config := single(KindText, true)
	config.Fields[0].Kind, config.Fields[0].Source, config.Fields[0].Value = KindBool, SourceFixed, "true"
	result := convert(t, config, instance(t))
	require.Equal(t, []map[string]any{{"FValue": true}}, result.Model["FEntity"])
	require.Equal(t, "true", result.Lines[0].Value)
}

func TestConvertReportsEverything(t *testing.T) {
	config := expense(t)
	config.Fields[config.index(t, "FOrgID.FNumber", false)].Value = ""
	in := instance(t, totalWidget, table(row("会议费", "100"), row("会议费", "200.5")))
	require.Equal(t, []string{"not_configured", "field_changed", "expense_item_missing"}, problemCodes(convert(t, config, in).Problems))
}

func TestConvertStopsOnAFailedLookup(t *testing.T) {
	base := newBase()
	base.fail = transport.WithClass(transport.ClassTransient, errors.New("network_error: x"))
	result, err := Convert(context.Background(), expense(t), instance(t, reasonWidget, totalWidget, table(row("差旅费", "300.5"))), base)
	require.Equal(t, base.fail, err)
	require.Empty(t, result)
	require.Len(t, base.calls, 1)
}

func TestProblemsHoldNoPrivateData(t *testing.T) {
	in := instance(t,
		`{"id":"w1","name":"private","type":"account","value":{"name":"private","number":"private"}}`,
		`{"id":"w2","name":"private","type":"amount","value":777.77,"ext":{"capitalValue":"private","currency":"private"}}`,
		`{"id":"w4","name":"private","type":"fieldList","value":[
			[{"id":"w5","name":"private","type":"input","value":{"private 777":"private"}},{"id":"w6","type":"amount","value":"private777","currency":"CNY"}],
			[{"id":"w5","type":"date","value":"private"},{"id":"w6","type":"amount","value":777,"currency":"CNY"}]]}`)
	result := convert(t, expense(t), in)
	require.Len(t, result.Problems, 5)
	for _, problem := range result.Problems {
		require.NotContains(t, problem.Message, "private")
		require.NotContains(t, problem.Message, "777")
	}
}
