package hr

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/stretchr/testify/require"
)

// newPositions has the departments 11 (D1) and 12 (D2) in both systems and
// only the position flow switched on.
func newPositions(t *testing.T, employees ...beisen.Employee) *fixture {
	t.Helper()
	f := newFixture(t, `{"beisenIdField":"`+sourceField+`"}`, positionFlow)
	f.organizations = []beisen.Organization{company(1, 0, "ROOT"), dept(11, 1, "D1"), dept(12, 1, "D2")}
	f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	f.kingdee.add("8", "D2", "部门D2", "", "200", "12")
	f.employees = employees
	f.positions = []beisen.Position{{OID: "P1", Name: "工程师", Active: true}, {OID: "P2", Name: "经理", Active: true}}
	return f
}

func assigned(position, org, forbid string) record {
	return record{"FSTAFFID": "5", "FPosition.FNumber": position, "FDept.FNumber": "D1", "FUseOrgId.FNumber": org, "FForbidStatus": forbid}
}

func TestPositionsFollowTheirDepartment(t *testing.T) {
	f := newPositions(t, person(501, 13, "P1"))
	f.organizations = append(f.organizations, dept(13, 1, "D3"))
	f.round()
	require.Equal(t, "所在部门 13 还没有同步完成：金蝶里没有", f.requireTaskOf("13:P1", retrying, "waiting").LastErrorMessage)
	require.Empty(t, f.kingdee.takeWrites())

	department := f.kingdee.add("9", "D3", "部门D3", "", "300", "13")
	for field, tc := range map[string]struct{ value, reason string }{
		"FDocumentStatus": {"A", "金蝶里未审核"},
		"FForbidStatus":   {forbidden, "金蝶里已禁用"},
	} {
		before := department[field]
		f.kingdee.change(func() { department[field] = tc.value })
		f.round()
		require.Contains(t, f.requireTaskOf("13:P1", retrying, "waiting").LastErrorMessage, tc.reason)
		f.kingdee.change(func() { department[field] = before })
	}
	f.round()
	f.requireTaskOf("13:P1", success, "")
	got := f.kingdee.position("13:P1")
	for field, want := range map[string]string{
		"FName": "工程师", "FDept.FNumber": "D3", "FUseOrgId.FNumber": "300", "FCreateOrgId.FNumber": "300", "FDocumentStatus": audited, "FForbidStatus": "A",
	} {
		require.Equal(t, want, got[field], field)
	}
	var link integrationModel.HubDocLink
	require.NoError(t, f.db.First(&link).Error)
	require.Equal(t, []string{"HR_ORG_HRPOST", got["FNumber"]}, []string{link.TargetType, link.TargetNo})
}

func TestDepartmentsAndPositionsTogether(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"))
	f.enable(positionFlow)
	f.employees = []beisen.Employee{person(501, 11, "P1"), person(502, 12, "P1")}
	f.positions = []beisen.Position{{OID: "P1", Name: "工程师", Active: true}}
	f.round()
	f.round() // a position may have looked before its department was there
	for _, key := range []string{"11", "12", "11:P1", "12:P1"} {
		f.requireTaskOf(key, success, "")
	}
	f.kingdee.takeWrites()
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
}

func TestSamePositionInTwoDepartments(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P1"), person(503, 11, "P1"))
	f.round()
	require.Equal(t, "D1", f.kingdee.position("11:P1")["FDept.FNumber"])
	require.Equal(t, "D2", f.kingdee.position("12:P1")["FDept.FNumber"])
	require.Len(t, f.kingdee.forms["HR_ORG_HRPOST"], 2)
	require.NotEmpty(t, f.kingdee.takeWrites())
	calls := f.kingdee.calls
	f.round()
	require.Equal(t, calls, f.kingdee.calls)
}

func TestPositionRename(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"))
	f.kingdee.refuseAudited = true
	f.kingdee.addPosition("21", "GW1", "旧名称", "D1", "100", "11:P1")
	f.round()
	f.requireTaskOf("11:P1", success, "")
	require.Equal(t, []string{"UnAudit 21", "Update 21 FName", "Submit 21", "Audit 21"}, f.kingdee.takeWrites())
	got := f.kingdee.position("11:P1")
	require.Equal(t, []string{"工程师", "GW1", audited}, []string{got["FName"], got["FNumber"], got["FDocumentStatus"]})
}

func TestPositionInAnotherDepartmentOfKingdee(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P2"))
	f.kingdee.addPosition("21", "GW1", "工程师", "D9", "100", "11:P1")
	f.kingdee.addPosition("22", "GW2", "经理", "D2", "100", "12:P2") // department 12 belongs to 200
	f.round()
	f.requireTaskOf("11:P1", success, "")
	f.requireTaskOf("12:P2", manual, "organization_changed")
	require.Equal(t, []string{"Update 21 FDept"}, f.kingdee.takeWrites())
	require.Equal(t, "D1", f.kingdee.position("11:P1")["FDept.FNumber"])
}

func TestUnusedPositionIsLeftAlone(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 11, "P2"))
	f.round()
	f.kingdee.takeWrites()
	f.employees = f.employees[1:]
	f.positions[0].Name = "新名称"
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	require.Equal(t, "A", f.kingdee.position("11:P1")["FForbidStatus"])

	f.positions = f.positions[1:] // Beisen has deleted it
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	f.requireTaskOf("11:P1", success, "")
}

func TestClosedPositionIsDisabled(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 11, "P2"))
	f.round()
	f.kingdee.takeWrites()
	f.positions[0].Active = false
	f.round()
	require.Empty(t, f.kingdee.takeWrites(), "somebody still has it")

	number := f.kingdee.position("11:P1")["FNumber"]
	assignment := assigned(number, "100", "A")
	f.kingdee.change(func() {
		f.kingdee.forms["BD_NEWSTAFF"] = []record{assignment, assigned(number, "100", forbidden), assigned(number, "200", "A")}
	})
	employees := f.employees
	f.employees = employees[1:]
	f.round()
	require.Equal(t, "还有 1 条任岗没有停用", f.requireTaskOf("11:P1", retrying, "waiting").LastErrorMessage)
	require.Empty(t, f.kingdee.takeWrites())

	f.kingdee.change(func() { assignment["FForbidStatus"] = forbidden })
	f.round()
	f.requireTaskOf("11:P1", success, "")
	require.Equal(t, forbidden, f.kingdee.position("11:P1")["FForbidStatus"])
	require.Equal(t, "A", f.kingdee.position("11:P2")["FForbidStatus"])

	f.employees, f.positions[0].Active, f.positions[0].Name = employees, true, "重新启用"
	f.round()
	f.requireTaskOf("11:P1", success, "")
	got := f.kingdee.position("11:P1")
	require.Equal(t, []string{"A", "重新启用", audited}, []string{got["FForbidStatus"], got["FName"], got["FDocumentStatus"]})
}

func TestPositionInAClosedDepartment(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P2"))
	f.round()
	f.kingdee.takeWrites()
	f.organization(11).Active = false
	f.round()
	require.Empty(t, f.kingdee.takeWrites(), "somebody still works there")
	f.employees = f.employees[1:]
	f.kingdee.change(func() { f.kingdee.forms["BD_Department"][0]["FForbidStatus"] = forbidden }) // even when the department was first
	f.round()
	f.requireTaskOf("11:P1", success, "")
	require.Equal(t, forbidden, f.kingdee.position("11:P1")["FForbidStatus"])
}

// A vacant position follows its last state in Beisen, not the one it was
// closed in.
func TestPositionReopenedWhileVacant(t *testing.T) {
	for name, switchTo := range map[string]func(f *fixture, open bool){
		"position":   func(f *fixture, open bool) { f.positions[0].Active = open },
		"department": func(f *fixture, open bool) { f.organization(11).Active = open },
	} {
		t.Run(name, func(t *testing.T) {
			f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P2"))
			f.round()
			f.employees = f.employees[1:]
			assignment := assigned(f.kingdee.position("11:P1")["FNumber"], "100", "A")
			f.kingdee.change(func() { f.kingdee.forms["BD_NEWSTAFF"] = []record{assignment} })
			f.kingdee.takeWrites()
			switchTo(f, false)
			f.round()
			f.requireTaskOf("11:P1", retrying, "waiting")
			switchTo(f, true)
			f.kingdee.change(func() { assignment["FForbidStatus"] = forbidden })
			f.round()
			f.requireTaskOf("11:P1", success, "")
			require.Empty(t, f.kingdee.takeWrites(), "reopened before it was disabled")

			switchTo(f, false)
			f.round()
			f.round() // still closed
			require.Len(t, f.kingdee.takeWrites(), 1)
			require.Equal(t, forbidden, f.kingdee.position("11:P1")["FForbidStatus"])
			switchTo(f, true) // with the same name, so only the last step enables it
			f.round()
			require.Len(t, f.kingdee.takeWrites(), 1)
			require.Equal(t, "A", f.kingdee.position("11:P1")["FForbidStatus"])
		})
	}
}

func TestClosedDepartmentIsDeleted(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P2"))
	f.round()
	f.employees = f.employees[1:]
	f.organization(11).Active = false
	f.round()
	require.Equal(t, forbidden, f.kingdee.position("11:P1")["FForbidStatus"])
	f.kingdee.takeWrites()
	f.organizations = slices.Delete(f.organizations, 1, 2)
	f.round()
	f.requireTaskOf("11:P1", success, "")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestNoPositionDetailsCreatesNoTasks(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"))
	f.positions = nil
	require.Equal(t, 1, f.runner.Tick(time.Now()))
	f.runner.Wait()
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.Where("flow = ?", positionFlow).First(&flow).Error)
	require.Equal(t, integrationModel.HubPollFailed, flow.LastPollStatus)
	require.Contains(t, flow.LastPollMessage, "职位")
	var tasks int64
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&tasks).Error)
	require.Zero(t, tasks)
}

func TestExistingPositionWithoutSourceID(t *testing.T) {
	f := newPositions(t, person(501, 11, "P1"), person(502, 12, "P2"))
	f.kingdee.addPosition("21", "GW1", "工程师", "D1", "100", "")
	f.kingdee.addPosition("22", "GW2", "经理", "D1", "200", "")                              // in another department
	f.kingdee.addPosition("23", "GW3", "经理", "D2", "100", "")                              // of another organization
	f.kingdee.addPosition("24", "GW4", "经理", "D2", "200", "")["FForbidStatus"] = forbidden // no longer used
	f.kingdee.addPosition("25", "GW5", "经理", "D2", "200", "12:P9")                         // another Beisen position
	f.round()
	require.Contains(t, f.requireTaskOf("11:P1", manual, "target_exists").LastErrorMessage, "GW1")
	f.requireTaskOf("12:P2", success, "")
	require.Len(t, f.kingdee.forms["HR_ORG_HRPOST"], 6)
}

func TestPositionUnknownToBeisen(t *testing.T) {
	f := newPositions(t, person(501, 11, "P7"), person(502, 11, "P8"))
	f.positions = append(f.positions, beisen.Position{OID: "P8", Active: true})
	f.round()
	f.requireTaskOf("11:P7", manual, "source_missing")
	f.requireTaskOf("11:P8", manual, "source_invalid")
	require.Empty(t, f.kingdee.takeWrites())

	f.positions = append(f.positions, beisen.Position{OID: "P7", Name: "顾问", Active: true})
	f.round()
	f.requireTaskOf("11:P7", success, "")
}

func TestInterruptedPositionChangeRestoresAudit(t *testing.T) {
	for name, tc := range map[string]struct {
		then         func(f *fixture)
		status, code string
	}{
		"goes on":     {func(*fixture) {}, success, ""},
		"unknown now": {func(f *fixture) { f.positions = f.positions[1:] }, manual, "source_missing"},
		"closed": {func(f *fixture) {
			f.positions[0].Active, f.employees = false, f.employees[1:]
			f.kingdee.forms["BD_NEWSTAFF"] = []record{assigned("GW1", "100", "A")}
		}, retrying, "waiting"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPositions(t, person(501, 11, "P1"), person(502, 11, "P2"))
			f.kingdee.refuseAudited = true
			f.kingdee.addPosition("21", "GW1", "工程师", "D1", "100", "11:P1")
			f.kingdee.addPosition("22", "GW2", "经理", "D1", "100", "11:P2")
			f.round()
			f.kingdee.change(func() { f.kingdee.dropUnAudit = true })
			f.positions[0].Name = "新名称"
			f.round()
			f.kingdee.change(func() { f.kingdee.offline = false })
			require.Equal(t, "D", f.kingdee.position("11:P1")["FDocumentStatus"])
			tc.then(f)
			f.round()
			f.requireTaskOf("11:P1", tc.status, tc.code)
			require.Equal(t, audited, f.kingdee.position("11:P1")["FDocumentStatus"])
		})
	}
}

func TestManyClosedPositionsWaitForAPerson(t *testing.T) {
	f := newPositions(t, person(500, 12, "P1"))
	for i := range int64(4) {
		oid := "Q" + string(rune('A'+i))
		f.positions = append(f.positions, beisen.Position{OID: oid, Name: "职位" + oid, Active: true})
		f.employees = append(f.employees, person(501+i, 11, oid))
	}
	f.round()
	f.kingdee.takeWrites()
	f.employees = f.employees[:1]
	f.organization(11).Active = false
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	require.NoError(t, hub.ApproveRemovals(f.db, Flows(), positionFlow, 4, 1, time.Now()))
	f.round()
	require.Len(t, f.kingdee.takeWrites(), 4)
	require.Equal(t, "A", f.kingdee.position("12:P1")["FForbidStatus"])
}

func TestEmptyRosterCreatesNoTasks(t *testing.T) {
	f := newPositions(t)
	require.Equal(t, 1, f.runner.Tick(time.Now()))
	f.runner.Wait()
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.Where("flow = ?", positionFlow).First(&flow).Error)
	require.Equal(t, integrationModel.HubPollFailed, flow.LastPollStatus)
	var tasks int64
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&tasks).Error)
	require.Zero(t, tasks)
}

func TestPositionTasksHoldNoNames(t *testing.T) {
	f := newPositions(t, person(987654, 11, "P1"), person(987655, 13, "P2"))
	f.round()
	f.requireTaskOf("11:P1", success, "")
	for _, rows := range []any{&[]integrationModel.HubTask{}, &[]integrationModel.HubTaskLog{}, &[]integrationModel.HubDocLink{}, &[]integrationModel.HubSourceItem{}, &[]integrationModel.HubFlow{}} {
		require.NoError(t, f.db.Find(rows).Error)
		encoded, err := json.Marshal(rows)
		require.NoError(t, err)
		for _, personal := range []string{"测试员工", "GH-0099", "987654", "987655"} {
			require.False(t, strings.Contains(string(encoded), personal), "%T holds %s", rows, personal)
		}
	}
}
