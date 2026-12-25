package beisen

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const (
	employeesEndpoint   = "Employee/GetEmployeeOfOrganization"
	employmentsEndpoint = "Employee/GetServiceInfoByIds"
	treeEndpoint        = "Organization/GetSubOrganizationTrees"
	organizationsByID   = "Organization/GetByIds"
	positionsEndpoint   = "Position/GetByOIds"
)

var today = time.Date(2026, 12, 25, 12, 0, 0, 0, transport.ChinaTime)

func person(id int) string {
	return fmt.Sprintf(`{"employeeInfo":{"userID":%d,"name":"员工%d","iDNumber":"虚构证件号"},"recordInfo":{"userID":%d,"jobNumber":"E%d","oIdDepartment":11,"oIdJobPosition":"p-1","employeeStatus":"3","employType":0,"serviceType":0,"entryDate":"2020-1-12","startDate":"2021-02-03T00:00:00","lastWorkDate":null,"homeAddress":"虚构证件号","translateProperties":{"EmployeeStatusText":"正式","EmployTypeText":"内部员工","ServiceTypeText":"主职"}}}`, id, id, id, id)
}

func page(scroll string, last bool, total int, people ...string) string {
	return fmt.Sprintf(`{"scrollId":%q,"isLastData":%t,"total":%d,"data":[%s],"code":"200","message":null}`, scroll, last, total, strings.Join(people, ","))
}

func TestEmployeesReadsEveryPage(t *testing.T) {
	fake := newFake(t)
	fake.reply(employeesEndpoint, page("s1", false, 3, person(1)), page("s2", false, 3, person(2)), page("s3", true, 3, person(3)))
	employees, err := fake.client().Employees(context.Background(), today, true)
	require.NoError(t, err)
	require.Len(t, employees, 3)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, transport.ChinaTime) }
	require.Equal(t, Employee{Name: "员工1", Employment: Employment{
		UserID: 1, DepartmentOID: 11, JobNumber: "E1", PositionOID: "p-1", Status: "3", StatusText: "正式",
		EmployType: "0", EmployTypeText: "内部员工", ServiceType: "0", ServiceTypeText: "主职",
		EntryDate: day(2020, 1, 12), StartDate: day(2021, 2, 3),
	}}, employees[0])

	bodies := fake.bodies[employeesEndpoint]
	require.Len(t, bodies, 3)
	for i, scroll := range []string{"", "s1", "s2"} {
		require.Equal(t, scroll, bodies[i]["scrollId"])
	}
	delete(bodies[0], "columns")
	require.Equal(t, map[string]any{
		"orgOId": 900100000., "includeSubOrg": true, "isWithDisable": true, "queryDate": "2026-12-25", "employType": []any{0., 2.},
		"isGetLatestRecord": true, "withDisabled": false, "scrollId": "", "capacity": 300., "isWithDeleted": false, "enableTranslate": true,
	}, bodies[0])

	_, err = fake.client().Employees(context.Background(), today, false)
	require.Error(t, err) // the fake repeats its last page
	require.Equal(t, false, fake.bodies[employeesEndpoint][3]["isGetLatestRecord"])
}

func TestEmployeesRefusesIncompleteData(t *testing.T) {
	for name, tc := range map[string]struct {
		pages []string
		calls int
		text  string
	}{
		"missing rows":   {[]string{page("s", true, 3, person(1), person(2))}, 1, "expected 3 rows, got 2"},
		"too many rows":  {[]string{page("s", false, 1, person(1)), page("s", false, 1, person(2))}, 2, "expected 1 rows, got 2"},
		"repeated":       {[]string{page("s", true, 2, person(1), person(1))}, 1, "an employee is repeated"},
		"empty page":     {[]string{page("s", false, 3, person(1)), page("s", false, 3)}, 2, "an empty page before the end"},
		"no scroll ID":   {[]string{page("", false, 3, person(1))}, 1, "a page is missing its scroll ID"},
		"nobody":         {[]string{page("", true, 0)}, 1, "no employees"},
		"no employee ID": {[]string{page("s", true, 1, `{"employeeInfo":{"name":"x"}}`)}, 1, "an employee has no ID"},
		"late failure":   {[]string{page("s", false, 2, person(1)), `{"code":"500"}`}, 2, "failed (code 500)"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFake(t)
			fake.reply(employeesEndpoint, tc.pages...)
			employees, err := fake.client().Employees(context.Background(), today, false)
			require.ErrorContains(t, err, tc.text)
			require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
			require.Nil(t, employees)
			require.Len(t, fake.bodies[employeesEndpoint], tc.calls)
		})
	}
}

func TestEmployeesAsksOnlyForNeededColumns(t *testing.T) {
	fake := newFake(t)
	fake.reply(employeesEndpoint, page("s", true, 1, person(1)))
	employees, err := fake.client().Employees(context.Background(), today, false)
	require.NoError(t, err)
	require.Equal(t, []any{"UserID", "Name", "JobNumber", "OIdDepartment", "OIdJobPosition", "EmployeeStatus",
		"EmployType", "ServiceType", "EntryDate", "StartDate", "LastWorkDate"}, fake.bodies[employeesEndpoint][0]["columns"])
	require.NotContains(t, fmt.Sprintf("%+v", employees), "虚构证件号")
}

func TestOrganizationsNeedsTheRoot(t *testing.T) {
	fake := newFake(t)
	root := `{"oId":900100000,"code":"ROOT","name":"示例集团","pOIdOrgAdmin":null,"broadType":"1","status":1,"isVirtualOrg":false,"translateProperties":{"BroadTypeText":"机构"}}`
	virtual := `{"oId":11,"code":"D1","name":"虚拟部","pOIdOrgAdmin":900100000,"broadType":"2","status":1,"isVirtualOrg":true}`
	closed := `{"oId":12,"code":"D2","name":"停用部","pOIdOrgAdmin":11,"broadType":"2","status":0,"isVirtualOrg":null}`
	fake.reply(treeEndpoint, `{"code":"200","data":{"900100000":[`+root+","+virtual+","+closed+`]}}`)
	organizations, err := fake.client().Organizations(context.Background(), today)
	require.NoError(t, err)
	require.Equal(t, []Organization{
		{OID: 900100000, Code: "ROOT", Name: "示例集团", BroadType: "1", BroadTypeText: "机构", Active: true},
		{OID: 11, ParentOID: 900100000, Code: "D1", Name: "虚拟部", BroadType: "2", Active: true, Virtual: true},
		{OID: 12, ParentOID: 11, Code: "D2", Name: "停用部", BroadType: "2"},
	}, organizations)
	require.Equal(t, map[string]any{
		"oIds": []any{900100000.}, "isWithSelf": true, "isWithDisable": true, "queryDate": "2026-12-25", "isWithDeleted": false, "enableTranslate": true,
		"columns": []any{"OId", "Code", "Name", "POIdOrgAdmin", "BroadType", "Status", "IsVirtualOrg"},
	}, fake.bodies[treeEndpoint][0])

	for _, reply := range []string{`{"code":"200","data":{"900100000":[` + virtual + `]}}`, `{"code":"200","data":{}}`, `{"code":"200","data":null}`} {
		fake.reply(treeEndpoint, reply)
		organizations, err = fake.client().Organizations(context.Background(), today)
		require.EqualError(t, err, "invalid_response: beisen organization list is incomplete (the root organization is missing)")
		require.Nil(t, organizations)
	}
}

func TestLooseValues(t *testing.T) {
	for raw, want := range map[string]Code{`3`: "3", `"3"`: "3", `" 3 "`: "3", `null`: "", `""`: ""} {
		var got Code
		require.NoError(t, json.Unmarshal([]byte(raw), &got))
		require.Equal(t, want, got, raw)
	}
	day := time.Date(2020, 1, 12, 0, 0, 0, 0, transport.ChinaTime)
	for raw, want := range map[string]time.Time{
		`"2020-1-12"`: day, `"2020-01-12"`: day, `"2020-01-12T00:00:00"`: day, `"2020-01-12 08:30:00.123"`: day,
		`"2020-01-11T16:00:00Z"`: day, `"2020-01-12T00:00:00+08:00"`: day,
		`null`: {}, `""`: {}, `"0001-01-01T00:00:00"`: {},
	} {
		var got Date
		require.NoError(t, json.Unmarshal([]byte(raw), &got), raw)
		require.True(t, want.Equal(time.Time(got)), raw)
	}
	var date Date
	err := json.Unmarshal([]byte(`"private-value"`), &date)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "private-value")
}

func TestLookupsAreBatchedByID(t *testing.T) {
	fake := newFake(t)
	fake.handlers[employmentsEndpoint] = func(body map[string]any) string {
		first := body["oIds"].([]any)[0].(float64)
		return fmt.Sprintf(`{"code":"200","data":[{"userID":%d,"employeeStatus":8,"lastWorkDate":"2026-12-24"}]}`, int(first))
	}
	ids := make([]int64, 0, 601)
	for i := range int64(600) {
		ids = append(ids, i+1)
	}
	ids = append(ids, 1)
	employments, err := fake.client().Employments(context.Background(), ids, true)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 301}, []int64{employments[0].UserID, employments[1].UserID})
	require.Equal(t, "8", employments[0].Status)
	bodies := fake.bodies[employmentsEndpoint]
	require.Len(t, bodies, 2)
	require.Len(t, bodies[0]["oIds"], 300)
	require.Len(t, bodies[1]["oIds"], 300)
	require.Equal(t, 1., bodies[0]["option"])
	require.NotContains(t, bodies[0]["columns"], "Name")

	_, err = fake.client().Employments(context.Background(), []int64{5}, false)
	require.NoError(t, err)
	last := fake.bodies[employmentsEndpoint][2]
	require.Equal(t, 0., last["option"])
	for _, field := range []string{"employType", "serviceType"} {
		require.Contains(t, last, field)
		require.Nil(t, last[field])
	}

	empty := newFake(t)
	employments, err = empty.client().Employments(context.Background(), nil, true)
	require.NoError(t, err)
	require.Empty(t, employments)
	positions, err := empty.client().Positions(context.Background(), []string{"", ""})
	require.NoError(t, err)
	require.Empty(t, positions)
	require.Empty(t, empty.tokenCalls)
}

func TestPositions(t *testing.T) {
	fake := newFake(t)
	fake.reply(positionsEndpoint, `{"code":"200","data":[{"oId":"p-1","code":"P1","name":"工程师","status":1},{"oId":"p-2","code":"P2","name":"旧岗位","status":"0"}]}`)
	positions, err := fake.client().Positions(context.Background(), []string{"p-1", "p-2", "p-1"})
	require.NoError(t, err)
	require.Equal(t, []Position{{OID: "p-1", Code: "P1", Name: "工程师", Active: true}, {OID: "p-2", Code: "P2", Name: "旧岗位"}}, positions)
	require.Equal(t, map[string]any{"oIds": []any{"p-1", "p-2"}, "isWithDeleted": false, "enableTranslate": true, "columns": []any{"OId", "Code", "Name", "Status"}}, fake.bodies[positionsEndpoint][0])
}

func TestQueryDateIsChinaTime(t *testing.T) {
	fake := newFake(t)
	fake.reply(employeesEndpoint, page("s", true, 1, person(1)))
	_, err := fake.client().Employees(context.Background(), time.Date(2026, 12, 31, 16, 30, 0, 0, time.UTC), false)
	require.NoError(t, err)
	require.Equal(t, "2027-01-01", fake.bodies[employeesEndpoint][0]["queryDate"])
}

func TestConnectionChecksTheRootOrganization(t *testing.T) {
	fake := newFake(t)
	fake.reply(organizationsByID, `{"code":"200","data":[{"oId":900100000}]}`, `{"code":"200","data":[]}`)
	require.NoError(t, fake.client().TestConnection(context.Background()))
	require.Equal(t, []any{900100000.}, fake.bodies[organizationsByID][0]["oIds"])
	err := fake.client().TestConnection(context.Background())
	require.EqualError(t, err, "configuration_error: beisen organization 900100000 does not exist")
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))
}

func TestAllEmployeesHasNoEmploymentTypeFilter(t *testing.T) {
	fake := newFake(t)
	fake.reply(employeesEndpoint, page("s", true, 1, person(1)))
	employees, err := fake.client().AllEmployees(context.Background(), today)
	require.NoError(t, err)
	require.Len(t, employees, 1)
	body := fake.bodies[employeesEndpoint][0]
	require.Contains(t, body, "employType")
	require.Nil(t, body["employType"])
	require.Equal(t, false, body["isGetLatestRecord"])
}
