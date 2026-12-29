package hr

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/stretchr/testify/require"
)

const (
	employeeForm   = "BD_Empinfo"
	assignmentForm = "BD_NEWSTAFF"
	userForm       = "SEC_User"
)

func worker(id, department int64, position string) beisen.Employee {
	e := person(id, department, position)
	e.JobNumber, e.Name = fmt.Sprintf("GH%d", id), fmt.Sprintf("测试%d", id)
	return e
}

// newEmployees has the departments 11 (D1) and 12 (D2) with the positions P1
// and P2 in both systems and only the employee flow switched on.
func newEmployees(t *testing.T, employees ...beisen.Employee) *fixture {
	t.Helper()
	f := newFixture(t, `{"beisenIdField":"`+sourceField+`"}`, employeeFlow)
	f.organizations = []beisen.Organization{company(1, 0, "ROOT"), dept(11, 1, "D1"), dept(12, 1, "D2"), virtual(dept(13, 11, "V"))}
	f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	f.kingdee.add("8", "D2", "部门D2", "", "200", "12")
	f.kingdee.addPosition("21", "GW1", "工程师", "D1", "100", "11:P1")
	f.kingdee.addPosition("22", "GW2", "经理", "D2", "200", "12:P2")
	f.employees = employees
	return f
}

// addTo stores any other document that Kingdee already has.
func (f *fakeKingdee) addTo(form string, values record) record {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := record{"FDocumentStatus": audited, "FForbidStatus": "A"}
	for field, value := range values {
		rec[field] = value
	}
	f.forms[form] = append(f.forms[form], rec)
	return rec
}

// leave takes the person off the list of people at work.
func (f *fixture) leave(userID int64, status string, daysAgo int) {
	f.t.Helper()
	for i, e := range f.employees {
		if e.UserID == userID {
			f.employees = append(f.employees[:i:i], f.employees[i+1:]...)
			break
		}
	}
	f.leftOn(userID, status, daysAgo)
}

func (f *fixture) leftOn(userID int64, status string, daysAgo int) {
	f.employments = []beisen.Employment{{UserID: userID, Status: status, LastWorkDate: time.Now().In(transport.ChinaTime).AddDate(0, 0, -daysAgo)}}
}

func TestNewEmployee(t *testing.T) {
	joined := worker(501, 13, "P1") // a virtual organization below 11
	joined.StartDate = time.Date(2026, 3, 2, 0, 0, 0, 0, transport.ChinaTime)
	f := newEmployees(t, joined)
	f.round()
	f.requireTaskOf("501", success, "")
	employee := f.kingdee.document(employeeForm, "501")
	for field, want := range map[string]string{
		"FNumber": "GH501", "FStaffNumber": "GH501", "FName": "测试501", "FCreateOrgId.FNumber": "100", "FUseOrgId.FNumber": "100",
		"FDocumentStatus": audited, "FForbidStatus": "A",
	} {
		require.Equal(t, want, employee[field], field)
	}
	assignment := f.kingdee.document(assignmentForm, "501:11:P1")
	for field, want := range map[string]string{
		"FEmpInfoId.FNumber": "GH501", "FDept.FNumber": "D1", "FPosition.FNumber": "GW1", "FUseOrgId.FNumber": "100", "FStartDate": "2026-03-02",
		"FDocumentStatus": audited, "FForbidStatus": "A",
	} {
		require.Equal(t, want, assignment[field], field)
	}

	calls := f.kingdee.calls
	f.round()
	require.Equal(t, calls, f.kingdee.calls, "nothing changed")
}

func TestEmployeesAreCreatedOnce(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"))
	f.kingdee.dropCreates = true // saved, but the answer never arrives
	f.round()
	f.round()
	f.requireTaskOf("501", success, "")
	require.Len(t, f.kingdee.forms[employeeForm], 1)
	require.Len(t, f.kingdee.forms[assignmentForm], 1)
}

func TestAllThreeFlowsTogether(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.enable(positionFlow)
	f.enable(employeeFlow)
	f.employees = []beisen.Employee{worker(501, 11, "P1")}
	f.positions = []beisen.Position{{OID: "P1", Name: "工程师", Active: true}}
	for range 3 { // each may look before the one it needs is done
		f.round()
	}
	for _, key := range []string{"11", "11:P1", "501"} {
		f.requireTaskOf(key, success, "")
	}
	f.kingdee.document(assignmentForm, "501:11:P1")
}

func TestEmployeeWaitsForThePosition(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P9"))
	f.round()
	require.Equal(t, "岗位 11:P9 还没有同步完成：金蝶里没有", f.requireTaskOf("501", retrying, "waiting").LastErrorMessage)
	require.Empty(t, f.kingdee.takeWrites())
}

func TestIncompleteEmployees(t *testing.T) {
	without := func(change func(*beisen.Employee)) beisen.Employee {
		e := worker(501, 11, "P1")
		change(&e)
		return e
	}
	for reason, e := range map[string]beisen.Employee{
		"北森没有填工号":          without(func(e *beisen.Employee) { e.JobNumber = "" }),
		"北森没有填姓名":          without(func(e *beisen.Employee) { e.Name = "" }),
		"这个人在北森不属于任何部门":    without(func(e *beisen.Employee) { e.DepartmentOID = 1 }),
		"北森未填职位，金蝶任岗必须有岗位": without(func(e *beisen.Employee) { e.PositionOID = "" }),
	} {
		f := newEmployees(t, e)
		f.round()
		require.Equal(t, reason, f.requireTaskOf("501", manual, "source_invalid").LastErrorMessage)
		require.Empty(t, f.kingdee.takeWrites())
	}
}

func TestExistingEmployeeWithoutBeisenID(t *testing.T) {
	for name, existing := range map[string]record{
		"number":       {"FID": "31", "FNumber": "gh501"},
		"staff number": {"FID": "31", "FNumber": "X", "FStaffNumber": "GH501"},
		"another ID":   {"FID": "31", "FNumber": "GH501", sourceField: "999"},
	} {
		f := newEmployees(t, worker(501, 11, "P1"))
		f.kingdee.addTo(employeeForm, existing)
		f.round()
		f.requireTaskOf("501", manual, "target_exists")
		require.Empty(t, f.kingdee.takeWrites(), name)
	}
}

func TestExistingAssignmentWithoutBeisenID(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"))
	f.kingdee.addTo(employeeForm, record{"FID": "31", "FNumber": "GH501", "FName": "测试501", sourceField: "501"})
	assignment := f.kingdee.addTo(assignmentForm, record{"FSTAFFID": "41", "FEmpInfoId.FNumber": "GH501", "FDept.FNumber": "D1", "FPosition.FNumber": "GW1"})
	f.round()
	f.requireTaskOf("501", manual, "target_exists")
	require.Empty(t, f.kingdee.takeWrites())

	f.kingdee.change(func() { assignment[sourceField] = "501:11:P1" })
	f.retryOf("501")
	f.round()
	f.requireTaskOf("501", success, "")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestEmployeeRenameAndNumberChange(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"))
	f.round()
	f.kingdee.takeWrites()
	id := f.kingdee.document(employeeForm, "501")["FID"]
	f.kingdee.refuseAudited = true
	f.employees[0].Name = "新姓名"
	f.round()
	f.requireTaskOf("501", success, "")
	require.Equal(t, []string{"UnAudit " + id, "Update " + id + " FName", "Submit " + id, "Audit " + id}, f.kingdee.takeWrites())

	f.employees[0].JobNumber = "GH777"
	f.round()
	f.requireTaskOf("501", manual, "number_changed")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestTransferAndBack(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"))
	f.round()
	employee := f.kingdee.document(employeeForm, "501")
	byHand := f.kingdee.addTo(assignmentForm, record{"FSTAFFID": "41", "FEmpInfoId.FNumber": "GH501", "FDept.FNumber": "D9", "FPosition.FNumber": "GW9"})
	other := f.kingdee.addTo(assignmentForm, record{"FSTAFFID": "42", "FEmpInfoId.FNumber": "GH501", "FDept.FNumber": "D1", sourceField: "5010:11:P1"})
	f.kingdee.takeWrites()

	f.employees[0].DepartmentOID, f.employees[0].PositionOID = 12, "P2"
	f.round()
	f.requireTaskOf("501", success, "")
	first, second := f.kingdee.document(assignmentForm, "501:11:P1"), f.kingdee.document(assignmentForm, "501:12:P2")
	require.Equal(t, []string{"Create " + second["FSTAFFID"], "Submit " + second["FSTAFFID"], "Audit " + second["FSTAFFID"], "Forbid " + first["FSTAFFID"]}, f.kingdee.takeWrites())
	require.Equal(t, "200", second["FUseOrgId.FNumber"])
	require.Equal(t, "A", byHand["FForbidStatus"])
	require.Equal(t, "A", other["FForbidStatus"])
	require.Equal(t, "A", employee["FForbidStatus"])

	f.employees[0].DepartmentOID, f.employees[0].PositionOID = 11, "P1"
	f.round()
	require.Equal(t, []string{"Enable " + first["FSTAFFID"], "Forbid " + second["FSTAFFID"]}, f.kingdee.takeWrites())
}

func TestLeaving(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"), worker(502, 11, "P1"))
	f.round()
	user := f.kingdee.addTo(userForm, record{"FUserID": "51", "FNumber": "u1", "FName": "测试501", "FLinkObject.FNumber": "GH501"})
	f.kingdee.takeWrites()
	employee, assignment := f.kingdee.document(employeeForm, "501"), f.kingdee.document(assignmentForm, "501:11:P1")

	f.leave(501, leftStatus, 0)
	f.round()
	f.requireTaskOf("501", success, "")
	require.Empty(t, f.kingdee.takeWrites(), "the last day of work")

	f.leftOn(501, leftStatus, 1)
	f.round()
	require.Equal(t, []string{"Forbid 51"}, f.kingdee.takeWrites())
	f.leftOn(501, leftStatus, 29)
	f.round()
	require.Empty(t, f.kingdee.takeWrites())

	f.leftOn(501, leftStatus, 30)
	f.round()
	f.requireTaskOf("501", success, "")
	require.Equal(t, []string{"Forbid " + assignment["FSTAFFID"], "Forbid " + employee["FID"]}, f.kingdee.takeWrites())

	f.kingdee.change(func() { employee["FForbidStatus"] = "A" }) // finance still needs it
	f.round()
	require.Empty(t, f.kingdee.takeWrites())

	f.kingdee.change(func() { employee["FForbidStatus"] = forbidden })
	f.employees, f.employments = append(f.employees, worker(501, 11, "P1")), nil // back at work
	f.round()
	f.requireTaskOf("501", success, "")
	require.Equal(t, []string{"Enable " + employee["FID"], "Enable " + assignment["FSTAFFID"]}, f.kingdee.takeWrites())
	require.Equal(t, forbidden, user["FForbidStatus"], "logins stay off")
}

func TestOnlyAClearAnswerMeansLeft(t *testing.T) {
	for name, tc := range map[string]struct {
		employments  []beisen.Employment
		status, code string
	}{
		"unknown to Beisen":      {nil, manual, "source_missing"},
		"unknown status":         {[]beisen.Employment{{UserID: 501, Status: "77"}}, manual, "status_unknown"},
		"no last day":            {[]beisen.Employment{{UserID: 501, Status: leftStatus}}, manual, "source_invalid"},
		"still at work":          {[]beisen.Employment{{UserID: 501, Status: "3"}}, success, ""},
		"left, but gone already": {[]beisen.Employment{{UserID: 501, Status: leftStatus, LastWorkDate: time.Now().AddDate(-1, 0, 0)}}, success, ""},
	} {
		f := newEmployees(t, worker(501, 11, "P1"), worker(502, 11, "P1"))
		f.round()
		f.kingdee.takeWrites()
		if name == "left, but gone already" {
			f.kingdee.change(func() { f.kingdee.forms[employeeForm] = nil })
		}
		f.employees, f.employments = f.employees[1:], tc.employments
		f.round()
		f.requireTaskOf("501", tc.status, tc.code)
		require.Empty(t, f.kingdee.takeWrites(), name)
	}
}

func TestUnresolvedAbsenceIsAskedAgain(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"), worker(502, 11, "P1"))
	f.round()
	f.leave(501, "77", 40)
	f.round()
	f.requireTaskOf("501", manual, "status_unknown")
	f.leftOn(501, leftStatus, 40)
	f.round()
	f.requireTaskOf("501", success, "")
	require.Equal(t, forbidden, f.kingdee.document(employeeForm, "501")["FForbidStatus"])
}

func TestManyLeavingAtOnceWait(t *testing.T) {
	var everybody []beisen.Employee
	for id := range int64(20) {
		everybody = append(everybody, worker(501+id, 11, "P1"))
	}
	f := newEmployees(t, everybody...)
	f.round()
	f.kingdee.takeWrites()
	for _, e := range everybody[:10] {
		f.employments = append(f.employments, beisen.Employment{UserID: e.UserID, Status: leftStatus, LastWorkDate: time.Now().AddDate(0, 0, -60)})
	}
	f.employees = everybody[10:]
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.Where("flow = ?", employeeFlow).First(&flow).Error)
	require.Equal(t, 10, flow.PendingRemovals)

	require.NoError(t, hub.ApproveRemovals(f.db, f.all, employeeFlow, 10, 1, time.Now()))
	f.round()
	require.Len(t, f.kingdee.takeWrites(), 20, "ten employees and their assignments")
}

// A code for people at work among leftStatuses would switch off everybody.
func TestLeftStatusOfSomebodyAtWork(t *testing.T) {
	odd := worker(501, 11, "P1")
	odd.Status = leftStatus
	f := newEmployees(t, odd)
	require.Equal(t, 1, f.runner.Tick(time.Now()))
	f.runner.Wait()
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.Where("flow = ?", employeeFlow).First(&flow).Error)
	require.NotEqual(t, integrationModel.HubPollSuccess, flow.LastPollStatus)
	require.Contains(t, flow.LastPollMessage, "leftStatuses")
	require.Zero(t, f.kingdee.calls)
}

func TestAccountThatAPersonHasToSwitchOff(t *testing.T) {
	linked := record{"FUserID": "51", "FName": "测试501", "FLinkObject.FNumber": "GH501"}
	for name, tc := range map[string]struct {
		users  []record
		refuse string
		code   string
	}{
		"refused":      {[]record{linked}, userForm, "account_refused"},
		"another name": {[]record{{"FUserID": "51", "FName": "别人", "FLinkObject.FNumber": "GH501"}}, "", "account_unclear"},
		"two users":    {[]record{linked, {"FUserID": "52", "FName": "测试501", "FLinkObject.FNumber": "GH501"}}, "", "account_unclear"},
	} {
		f := newEmployees(t, worker(501, 11, "P1"), worker(502, 11, "P1"))
		f.round()
		var users []record
		for _, user := range tc.users {
			users = append(users, f.kingdee.addTo(userForm, user))
		}
		f.kingdee.takeWrites()
		f.kingdee.refuseForbid = tc.refuse
		f.leave(501, leftStatus, 5)
		f.round()
		task := f.requireTaskOf("501", manual, tc.code)
		require.NotContains(t, task.LastErrorMessage, "测试501", name)
		require.Empty(t, f.kingdee.takeWrites(), name)

		f.kingdee.change(func() {
			for _, user := range users {
				user["FForbidStatus"] = forbidden
			}
		})
		f.retryOf("501")
		f.round()
		f.requireTaskOf("501", success, "")
	}
}

// Names and job numbers belong into the encrypted payload only.
func TestEmployeeRecordsHoldNoNames(t *testing.T) {
	f := newEmployees(t, worker(501, 11, "P1"), worker(502, 11, ""))
	f.kingdee.addTo(employeeForm, record{"FID": "31", "FNumber": "GH501"})
	f.round()
	f.requireTaskOf("501", manual, "target_exists")
	var logs []integrationModel.HubTaskLog
	var tasks []integrationModel.HubTask
	require.NoError(t, f.db.Find(&logs).Error)
	require.NoError(t, f.db.Find(&tasks).Error)
	require.NotEmpty(t, logs)
	stored, err := json.Marshal([]any{logs, tasks})
	require.NoError(t, err)
	require.NotContains(t, string(stored), "测试50")
	require.NotContains(t, string(stored), "GH50")
}
