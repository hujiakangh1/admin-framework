package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const (
	queryEndpoint = "POST approval/v4/instances/query"
	noNextPage    = "invalid_response: feishu approval query did not return the next page"
	badQueryReply = "invalid_response: feishu approval query returned an unexpected response"
)

var queryStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// row is one line of the approval query; an empty status is approved.
func row(code, status string) string {
	if status == "" {
		status = "approved"
	}
	return fmt.Sprintf(`{"approval":{"code":"DEF-1"},"instance":{"code":%q,"serial_id":"S-%s","end_time":"1767225600123","status":%q}}`, code, code, status)
}

// page has more pages when next is not empty; next "-" omits the token.
func page(next string, rows ...string) string {
	token, more := next, next != ""
	if next == "-" {
		token = ""
	}
	return fmt.Sprintf(`{"code":0,"data":{"count":1,"instance_list":[%s],"has_more":%t,"page_token":%q}}`, strings.Join(rows, ","), more, token)
}

func approvedOnDay(fake *fakeFeishu) ([]Approval, error) {
	return fake.client().ApprovedInstances(context.Background(), "DEF-1", queryStart, queryStart.Add(time.Hour))
}

func codes(approvals []Approval) []string {
	var list []string
	for _, a := range approvals {
		list = append(list, a.InstanceCode)
	}
	return list
}

func TestApprovedInstancesSplitsTheRange(t *testing.T) {
	const month = 30 * 24 * time.Hour
	fake := newFake(t)
	fake.reply(queryEndpoint, page(""))
	to := queryStart.Add(3*month - time.Millisecond)
	approvals, err := fake.client().ApprovedInstances(context.Background(), "DEF-1", queryStart, to)
	require.NoError(t, err)
	require.Empty(t, approvals)
	require.Len(t, fake.calls, 3)
	next := queryStart.UnixMilli()
	for _, call := range fake.calls {
		require.Equal(t, "200", call.query.Get("page_size"))
		require.Equal(t, "DEF-1", call.body["approval_code"])
		require.Equal(t, "APPROVED", call.body["instance_status"])
		require.Equal(t, strconv.FormatInt(next, 10), call.body["instance_start_time_from"])
		next += month.Milliseconds()
		require.Equal(t, strconv.FormatInt(next-1, 10), call.body["instance_start_time_to"])
	}
	require.Equal(t, to.UnixMilli(), next-1)
}

func TestApprovedInstancesReadsEveryPage(t *testing.T) {
	fake := newFake(t)
	fake.reply(queryEndpoint, page("a", row("I1", "")), page("b"), page("", row("I2", "")))
	approvals, err := approvedOnDay(fake)
	require.NoError(t, err)
	ended := time.UnixMilli(1767225600123)
	require.Equal(t, []Approval{{InstanceCode: "I1", SerialNumber: "S-I1", EndedAt: ended}, {InstanceCode: "I2", SerialNumber: "S-I2", EndedAt: ended}}, approvals)
	var tokens []string
	for _, call := range fake.calls {
		tokens = append(tokens, call.query.Get("page_token"))
	}
	require.Equal(t, []string{"", "a", "b"}, tokens)
}

// The sample token in Feishu's documentation is a search scroll ID, which can
// stay the same on every page.
func TestApprovedInstancesAcceptsAnUnchangedPageToken(t *testing.T) {
	fake := newFake(t)
	fake.reply(queryEndpoint, page("a", row("I1", "")), page("a", row("I2", "")), page("", row("I3", "")))
	approvals, err := approvedOnDay(fake)
	require.NoError(t, err)
	require.Equal(t, []string{"I1", "I2", "I3"}, codes(approvals))
}

func TestApprovedInstancesRefusesAnEndlessList(t *testing.T) {
	for reply, calls := range map[string]int{page("-", row("I1", "")): 1, page("a", row("I1", "")): 11, page("a"): 10} {
		fake := newFake(t)
		fake.reply(queryEndpoint, reply)
		approvals, err := approvedOnDay(fake)
		require.EqualError(t, err, noNextPage)
		require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
		require.Nil(t, approvals)
		require.Len(t, fake.calls, calls)
	}
}

func TestApprovedInstancesKeepsOnlyApproved(t *testing.T) {
	fake := newFake(t)
	fake.reply(queryEndpoint, page("", row("I1", "approved"), row("I3", "deleted"), row("I2", "APPROVED")))
	approvals, err := approvedOnDay(fake)
	require.NoError(t, err)
	require.Equal(t, []string{"I1", "I2"}, codes(approvals))

	for _, bad := range []string{row("", ""), `{}`, `{"instance":{"code":"I3","status":"approved","end_time":"soon"}}`} {
		fake = newFake(t)
		fake.reply(queryEndpoint, page("", row("I1", ""), bad))
		approvals, err = approvedOnDay(fake)
		require.EqualError(t, err, badQueryReply, bad)
		require.Nil(t, approvals)
	}
}

func TestApprovedInstancesListsAnInstanceOnce(t *testing.T) {
	fake := newFake(t)
	fake.reply(queryEndpoint, page("a", row("I1", "")), page("", row("I1", ""), row("I2", "")))
	approvals, err := approvedOnDay(fake)
	require.NoError(t, err)
	require.Equal(t, []string{"I1", "I2"}, codes(approvals))
}

func TestInvalidArguments(t *testing.T) {
	ctx := context.Background()
	fake := newFake(t)
	client := fake.client()
	for name, call := range map[string]func() error{
		"approval": func() error {
			_, err := client.ApprovedInstances(ctx, " ", queryStart, queryStart)
			return err
		},
		"range": func() error {
			_, err := client.ApprovedInstances(ctx, "DEF-1", queryStart, queryStart.Add(-time.Second))
			return err
		},
		"instance":   func() error { _, err := client.Instance(ctx, ""); return err },
		"definition": func() error { _, err := client.Definition(ctx, " "); return err },
		"user":       func() error { _, err := client.EmployeeNumber(ctx, ""); return err },
		"department": func() error { _, err := client.DepartmentName(ctx, ""); return err },
	} {
		err := call()
		require.ErrorContains(t, err, "configuration_error: ", name)
		require.Equal(t, transport.ClassRejected, transport.ClassOf(err), name)
	}
	require.Empty(t, fake.tokenCalls)
}

// instanceReply follows the sample in Feishu's documentation. An empty form
// leaves the field out.
func instanceReply(form string) string {
	data := map[string]any{
		"approval_name": "日常报销", "start_time": "1564590532967", "end_time": "1767225600123",
		"user_id": "u1", "open_id": "ou_1", "serial_number": "202601010001", "department_id": "od-1",
		"status": "APPROVED", "uuid": "x", "reverted": false,
		"approval_code": "DEF-1", "instance_code": "I1",
	}
	if form != "" {
		data["form"] = form
	}
	encoded, _ := json.Marshal(map[string]any{"code": 0, "msg": "success", "data": data})
	return string(encoded)
}

func TestInstance(t *testing.T) {
	const form = `[
		{"id":"w1","custom_id":"","name":"总金额","type":"amount","ext":{"currency":"CNY"},"value":1234.50},
		{"id":"w2","name":"费用类型","type":"radioV2","ext":null,"value":"差旅费"},
		{"id":"w3","name":"同行人","type":"contact","value":["u2"],"open_ids":["ou_2"]},
		{"id":"w4","name":"明细","type":"fieldList","value":[[{"id":"w5","name":"金额","type":"amount","value":1}]]}
	]`
	fake := newFake(t)
	fake.reply("GET approval/v4/instances/I1", instanceReply(form))
	instance, err := fake.client().Instance(context.Background(), "I1")
	require.NoError(t, err)
	require.Equal(t, "open_id", fake.calls[0].query.Get("user_id_type"))

	widgets := instance.Widgets
	instance.Widgets = nil
	require.Equal(t, Instance{
		Code: "I1", ApprovalCode: "DEF-1", ApprovalName: "日常报销", SerialNumber: "202601010001",
		Status: "APPROVED", ApplicantOpenID: "ou_1", DepartmentID: "od-1", EndedAt: time.UnixMilli(1767225600123),
	}, instance)
	require.Len(t, widgets, 4)
	require.Equal(t, Widget{ID: "w1", Name: "总金额", Type: "amount", Value: json.RawMessage(`1234.50`), Ext: json.RawMessage(`{"currency":"CNY"}`)}, widgets[0])
	require.Equal(t, `"差旅费"`, string(widgets[1].Value))
	require.Equal(t, []string{"ou_2"}, widgets[2].OpenIDs)
	var rows [][]Widget
	require.NoError(t, json.Unmarshal(widgets[3].Value, &rows))
	require.Equal(t, Widget{ID: "w5", Name: "金额", Type: "amount", Value: json.RawMessage(`1`)}, rows[0][0])
}

func TestInstanceStates(t *testing.T) {
	fake := newFake(t)
	fake.reply("GET approval/v4/instances/I1",
		strings.Replace(instanceReply("[]"), `"reverted":false`, `"reverted":true`, 1),
		strings.Replace(instanceReply("[]"), `"end_time":"1767225600123"`, `"end_time":"0"`, 1),
		strings.Replace(instanceReply("[]"), `"instance_code":"I1"`, `"instance_code":""`, 1),
	)
	client := fake.client()
	instance, err := client.Instance(context.Background(), "I1")
	require.NoError(t, err)
	require.True(t, instance.Reverted)
	instance, err = client.Instance(context.Background(), "I1")
	require.NoError(t, err)
	require.True(t, instance.EndedAt.IsZero())
	_, err = client.Instance(context.Background(), "I1")
	require.EqualError(t, err, "invalid_response: feishu approval instance returned an unexpected response")
}

func TestInstanceCodeIsEscaped(t *testing.T) {
	fake := newFake(t)
	fake.reply("GET approval/v4/instances/a%2Fb%3Fc", instanceReply("[]"))
	_, err := fake.client().Instance(context.Background(), "a/b?c")
	require.NoError(t, err)
}

func TestUnreadableForm(t *testing.T) {
	for _, form := range []string{"", "private{", "null", `{"id":"private"}`} {
		fake := newFake(t)
		fake.reply("GET approval/v4/instances/I1", instanceReply(form))
		_, err := fake.client().Instance(context.Background(), "I1")
		require.EqualError(t, err, "invalid_response: feishu approval instance returned an unexpected response", form)
		require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
	}
}

// Whether an approval still counts must not depend on its form.
func TestStateWithoutAForm(t *testing.T) {
	for _, change := range [][2]string{{`"status":"APPROVED"`, `"status":"DELETED"`}, {`"reverted":false`, `"reverted":true`}} {
		fake := newFake(t)
		fake.reply("GET approval/v4/instances/I1", strings.Replace(instanceReply(""), change[0], change[1], 1))
		instance, err := fake.client().Instance(context.Background(), "I1")
		require.NoError(t, err, change[1])
		require.Equal(t, "I1", instance.Code)
		require.Empty(t, instance.Widgets)
	}
}

func TestDefinition(t *testing.T) {
	reply := func(status, form string) string {
		encoded, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"approval_name": "日常报销", "status": status, "form": form}})
		return string(encoded)
	}
	const form = `[{"id":"w1","custom_id":"x","name":"事由","type":"textarea","printable":true,"required":true},
		{"id":"w4","name":"明细","type":"fieldList","required":false,"children":[{"id":"w5","name":"金额","type":"amount","required":true}]}]`
	fake := newFake(t)
	fake.reply("GET approval/v4/approvals/DEF-1", reply("ACTIVE", form), reply("INACTIVE", "[]"), reply("ACTIVE", "private{"))
	client := fake.client()
	definition, err := client.Definition(context.Background(), "DEF-1")
	require.NoError(t, err)
	require.Equal(t, Definition{Name: "日常报销", Active: true, Fields: []Field{
		{ID: "w1", Name: "事由", Type: "textarea", Required: true},
		{ID: "w4", Name: "明细", Type: "fieldList", Children: []Field{{ID: "w5", Name: "金额", Type: "amount", Required: true}}},
	}}, definition)
	definition, err = client.Definition(context.Background(), "DEF-1")
	require.NoError(t, err)
	require.False(t, definition.Active)
	_, err = client.Definition(context.Background(), "DEF-1")
	require.EqualError(t, err, "invalid_response: feishu approval definition returned an unexpected response")
}

// Feishu documents the columns of a detail table under value, and shows them
// under children where a table is inside another widget.
func TestDefinitionReadsBothTableFormats(t *testing.T) {
	const columns = `[{"id":"w5","name":"金额","type":"amount","required":true}]`
	for _, table := range []string{
		`{"id":"w4","name":"明细","type":"fieldList","value":` + columns + `}`,
		`{"id":"w4","name":"明细","type":"fieldList","children":` + columns + `}`,
		`{"id":"w4","name":"明细","type":"fieldList","value":"x","children":` + columns + `}`,
	} {
		fields, ok := parseForm[Field]("[" + table + `,{"id":"w6","name":"日期","type":"date","value":"YYYY-MM-DD"}]`)
		require.True(t, ok, table)
		require.Equal(t, []Field{
			{ID: "w4", Name: "明细", Type: "fieldList", Children: []Field{{ID: "w5", Name: "金额", Type: "amount", Required: true}}},
			{ID: "w6", Name: "日期", Type: "date"},
		}, fields)
	}
	_, ok := parseForm[Field](`[{"id":"w4","type":"fieldList","value":"x"}]`)
	require.False(t, ok)
}

func TestEmployeeNumber(t *testing.T) {
	fake := newFake(t)
	fake.reply("GET contact/v3/users/ou_1",
		`{"code":0,"data":{"user":{"name":"张三","mobile":"13000000000","employee_no":" 1001 "}}}`,
		`{"code":0,"data":{"user":{"name":"张三"}}}`,
		`{"code":0,"data":{}}`)
	client := fake.client()
	number, err := client.EmployeeNumber(context.Background(), "ou_1")
	require.NoError(t, err)
	require.Equal(t, "1001", number)
	require.Equal(t, "open_id", fake.calls[0].query.Get("user_id_type"))
	number, err = client.EmployeeNumber(context.Background(), "ou_1")
	require.NoError(t, err)
	require.Empty(t, number)
	_, err = client.EmployeeNumber(context.Background(), "ou_1")
	require.EqualError(t, err, "invalid_response: feishu user returned an unexpected response")
}

func TestDepartmentName(t *testing.T) {
	fake := newFake(t)
	fake.reply("GET contact/v3/departments/od-1", `{"code":0,"data":{"department":{"name":" 财务部 "}}}`, `{"code":0,"data":{"department":{"open_department_id":"od-1"}}}`, `{"code":0,"data":{}}`)
	client := fake.client()
	name, err := client.DepartmentName(context.Background(), "od-1")
	require.NoError(t, err)
	require.Equal(t, "财务部", name)
	require.Equal(t, "open_department_id", fake.calls[0].query.Get("department_id_type"))
	_, err = client.DepartmentName(context.Background(), "od-1")
	require.EqualError(t, err, "configuration_error: feishu returned no department name; the app needs the permission contact:department.base:readonly")
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
	_, err = client.DepartmentName(context.Background(), "od-1")
	require.EqualError(t, err, "invalid_response: feishu department returned an unexpected response")
}

func TestApprovedInstancesStartTime(t *testing.T) {
	line := func(code, startTime string) string {
		return fmt.Sprintf(`{"instance":{"code":%q,"status":"approved"%s}}`, code, startTime)
	}
	fake := newFake(t)
	fake.reply(queryEndpoint, page("", line("I1", `,"start_time":"1766592000000"`), line("I2", ""), line("I3", `,"start_time":"0"`)))
	approvals, err := approvedOnDay(fake)
	require.NoError(t, err)
	require.Len(t, approvals, 3)
	require.True(t, approvals[0].StartedAt.Equal(time.UnixMilli(1766592000000)))
	require.True(t, approvals[1].StartedAt.IsZero())
	require.True(t, approvals[2].StartedAt.IsZero())
}

// Reverting or changing an approved request makes a new instance that names the
// first one.
func TestInstanceOfARevertAndAChange(t *testing.T) {
	for name, test := range map[string]struct{ field, reverted, modified string }{
		"plain":  {"", "", ""},
		"revert": {`"reverted_instance_code":"I0",`, "I0", ""},
		"change": {`"modified_instance_code":"I0",`, "", "I0"},
	} {
		fake := newFake(t)
		fake.reply("GET approval/v4/instances/I1", strings.Replace(instanceReply("[]"), `"data":{`, `"data":{`+test.field, 1))
		instance, err := fake.client().Instance(context.Background(), "I1")
		require.NoError(t, err, name)
		require.Equal(t, []string{test.reverted, test.modified}, []string{instance.RevertedCode, instance.ModifiedCode}, name)
	}
}
