package hr

import (
	"slices"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/stretchr/testify/require"
)

const (
	success  = integrationModel.HubStatusSuccess
	manual   = integrationModel.HubStatusManual
	retrying = integrationModel.HubStatusRetrying
)

func TestNewDepartmentTree(t *testing.T) {
	f := newDepartments(t, dept(13, 12, ""), dept(12, 11, "D2"), dept(11, 1, "D1"))
	f.round()
	for _, oid := range []int64{11, 12, 13} {
		f.requireTask(oid, success, "")
	}
	for oid, want := range map[int64]record{
		11: {"FNumber": "D1", "FName": "部门D1"},
		12: {"FNumber": "D2", "FName": "部门D2", "FParentID.FNumber": "D1"},
		13: {"FNumber": "BS13", "FName": "部门", "FParentID.FNumber": "D2"}, // no code in Beisen
	} {
		got := f.kingdee.department(oid)
		want["FUseOrgId.FNumber"], want["FCreateOrgId.FNumber"], want["FDocumentStatus"], want["FForbidStatus"] = "100", "100", "C", "A"
		for field, value := range want {
			require.Equal(t, value, got[field], "%d %s", oid, field)
		}
	}
	require.NotContains(t, f.kingdee.department(11), "FParentID.FNumber")

	var waited int64
	require.NoError(t, f.db.Model(&integrationModel.HubTaskLog{}).Where("result = ?", integrationModel.HubResultWaiting).Count(&waited).Error)
	require.Zero(t, waited)
	var link integrationModel.HubDocLink
	require.NoError(t, f.db.Where("source_no = ?", "12").First(&link).Error)
	require.Equal(t, []string{"BD_Department", "D2"}, []string{link.TargetType, link.TargetNo})
}

func TestSecondPollWritesNothing(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"))
	f.round()
	require.NotEmpty(t, f.kingdee.takeWrites())
	calls := f.kingdee.calls
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	require.Equal(t, calls, f.kingdee.calls)
}

func TestRenameAndMove(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 1, "D2"), dept(13, 11, "D3"))
	f.kingdee.add("7", "OLD3", "部门D3", "D1", "100", "13")
	f.round()
	f.kingdee.takeWrites()
	f.organization(13).Name = "新名称"
	f.round()
	require.Equal(t, []string{"Update 7 FName"}, f.kingdee.takeWrites())

	f.organization(13).ParentOID = 12
	f.organization(13).Code = "D9" // Kingdee keeps its number
	f.round()
	require.Equal(t, []string{"Update 7 FParentID"}, f.kingdee.takeWrites())
	got := f.kingdee.department(13)
	require.Equal(t, []string{"新名称", "D2", "OLD3"}, []string{got["FName"], got["FParentID.FNumber"], got["FNumber"]})

	f.organization(13).ParentOID = 1 // to the top
	f.round()
	f.requireTask(13, success, "")
	require.Empty(t, f.kingdee.department(13)["FParentID.FNumber"])
}

func TestAuditedDepartmentRefusesUpdate(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseAudited = true
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")
	f.round()
	f.requireTask(11, success, "")
	require.Equal(t, []string{"UnAudit 7", "Update 7 FName", "Submit 7", "Audit 7"}, f.kingdee.takeWrites())
	require.Equal(t, "部门D1", f.kingdee.department(11)["FName"])
}

func TestFailedUpdateRestoresAudit(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseAudited, f.kingdee.refuseName = true, "部门D1"
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")
	f.round()
	f.requireTask(11, manual, "rejected:11")
	got := f.kingdee.department(11)
	require.Equal(t, []string{"旧名称", audited}, []string{got["FName"], got["FDocumentStatus"]})
}

func TestAuditThatCannotBeRestoredIsReported(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseAudited, f.kingdee.refuseName, f.kingdee.refuseSubmit = true, "部门D1", true
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")
	f.round()
	require.Contains(t, f.requireTask(11, manual, "audit_lost").LastErrorMessage, "D1")
}

// interrupted leaves department 11 un-audited because the network failed in the
// middle of a rename.
func interrupted(t *testing.T) *fixture {
	t.Helper()
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 1, "D2"))
	f.mapCompany("SZ", "200")
	f.kingdee.refuseAudited = true
	f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	f.round()
	f.kingdee.change(func() { f.kingdee.dropUnAudit = true })
	f.organization(11).Name = "新名称"
	f.round()
	require.NotEqual(t, success, f.task(11).Status)
	f.kingdee.change(func() { f.kingdee.offline = false })
	require.Equal(t, "D", f.kingdee.department(11)["FDocumentStatus"])
	return f
}

func TestInterruptedChangeRestoresAudit(t *testing.T) {
	for name, tc := range map[string]struct {
		then         func(f *fixture)
		status, code string
		kingdeeName  string
	}{
		"goes on":      {func(*fixture) {}, success, "", "新名称"},
		"name refused": {func(f *fixture) { f.kingdee.refuseName = "新名称" }, manual, "rejected:11", "部门D1"},
		"missing":      {func(f *fixture) { f.organizations = slices.Delete(f.organizations, 1, 2) }, manual, "source_missing", "部门D1"},
		"no parent":    {func(f *fixture) { f.organization(11).ParentOID = 99 }, manual, "parent_missing", "部门D1"},
		"another company": {func(f *fixture) {
			f.organizations = append(f.organizations, company(2, 1, "SZ"))
			f.organization(11).ParentOID = 2
		}, manual, "organization_changed", "部门D1"},
		"waits for its parent": {func(f *fixture) {
			f.organizations = append(f.organizations, closed(dept(13, 1, "D3")))
			f.organization(11).ParentOID = 13
		}, retrying, "waiting", "部门D1"},
		"closed": {func(f *fixture) {
			f.organization(11).Active = false
			f.kingdee.forms["BD_NEWSTAFF"] = []record{{"FSTAFFID": "5", "FDept.FNumber": "D1", "FUseOrgId.FNumber": "100", "FForbidStatus": "A"}}
		}, retrying, "waiting", "部门D1"},
	} {
		t.Run(name, func(t *testing.T) {
			f := interrupted(t)
			tc.then(f)
			f.round()
			f.requireTask(11, tc.status, tc.code)
			got := f.kingdee.department(11)
			require.Equal(t, []string{audited, tc.kingdeeName}, []string{got["FDocumentStatus"], got["FName"]})
		})
	}
}

func TestInterruptedChangeThatCannotBeRestored(t *testing.T) {
	for name, then := range map[string]func(f *fixture){
		"audit_lost":     func(f *fixture) { f.kingdee.refuseName = "新名称" },
		"source_missing": func(f *fixture) { f.organizations = slices.Delete(f.organizations, 1, 2) },
	} {
		t.Run(name, func(t *testing.T) {
			f := interrupted(t)
			f.kingdee.refuseSubmit = true
			then(f)
			f.round()
			require.Contains(t, f.requireTask(11, manual, name).LastErrorMessage, "未审核")
		})
	}
}

func TestRenameWhileInReview(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseAudited = true
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")["FDocumentStatus"] = "B"
	f.round()
	f.requireTask(11, success, "")
	require.Equal(t, "部门D1", f.kingdee.department(11)["FName"])
}

// With a wrong key field Kingdee saves a new document. That must stop there.
func TestWrongKeyFieldCreatesNoMoreDocuments(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")
	f.kingdee.wrongKey = true
	f.round()
	f.requireTask(11, manual, "rejected")
	require.Equal(t, []string{"Create 101"}, f.kingdee.takeWrites())
}

func TestDepartmentInUseCannotBeReopened(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseAudited, f.kingdee.refuseUnAudit = true, true
	f.kingdee.add("7", "D1", "旧名称", "", "100", "11")
	f.round()
	f.requireTask(11, manual, "target_in_use")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestChildWaitsForItsParent(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"))
	require.NoError(t, f.db.Unscoped().Where("1 = 1").Delete(&integrationModel.KingdeeLingxingMapping{}).Error)
	f.round()
	f.requireTask(11, manual, "mapping_missing")
	f.requireTask(12, manual, "mapping_missing")
	f.mapCompany("ROOT", "100")
	f.retry(12)
	f.round()
	require.Equal(t, "上级部门 11 还没有同步完成：金蝶里没有", f.requireTask(12, retrying, "waiting").LastErrorMessage)
	require.Empty(t, f.kingdee.takeWrites())
	f.retry(11)
	f.round()
	f.requireTask(11, success, "")
	f.requireTask(12, success, "")
}

func TestChildWaitsUntilItsParentIsUsable(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"))
	parent := f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	f.round()
	f.requireTask(12, success, "")
	for field, tc := range map[string]struct{ value, reason string }{
		"FDocumentStatus":   {"D", "金蝶里未审核"},
		"FForbidStatus":     {forbidden, "金蝶里已禁用"},
		"FUseOrgId.FNumber": {"200", "在金蝶属于组织 200，应为 100"},
	} {
		before := parent[field]
		f.kingdee.change(func() { parent[field] = tc.value })
		f.organization(12).Name += "改"
		f.round()
		require.Contains(t, f.requireTask(12, retrying, "waiting").LastErrorMessage, tc.reason)
		f.kingdee.change(func() { parent[field] = before })
		f.round()
		f.requireTask(12, success, "")
	}
}

func TestChildOfARepeatedParentWaits(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"))
	f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	extra := f.kingdee.add("8", "X", "部门X", "", "100", "11")
	f.round()
	f.requireTask(11, manual, "target_repeated")
	f.requireTask(12, retrying, "waiting")
	f.kingdee.change(func() { extra[sourceField] = "" })
	f.retry(11)
	f.round()
	f.requireTask(11, success, "")
	f.requireTask(12, success, "")
}

// Kingdee allows no circle while 11 > 12 > 13 changes places.
func TestTurnedAroundDepartments(t *testing.T) {
	for name, parents := range map[string]map[int64]int64{
		"13 > 12 > 11": {13: 1, 12: 13, 11: 12},
		"13 > 11 > 12": {13: 1, 11: 13, 12: 11},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"), dept(13, 12, "D3"))
			f.round()
			for oid, parent := range parents {
				f.organization(oid).ParentOID = parent
			}
			for range 3 {
				f.round()
				for oid := range parents {
					require.NotEqual(t, manual, f.task(oid).Status, f.task(oid).LastErrorMessage)
				}
			}
			numbers := map[int64]string{1: "", 11: "D1", 12: "D2", 13: "D3"}
			for oid, parent := range parents {
				f.requireTask(oid, success, "")
				require.Equal(t, numbers[parent], f.kingdee.department(oid)["FParentID.FNumber"])
			}
		})
	}
}

func TestDisabledDepartment(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"), dept(13, 1, "D3"))
	f.round()
	assignment := record{"FSTAFFID": "5", "FDept.FNumber": "D2", "FUseOrgId.FNumber": "100", "FForbidStatus": "A"}
	f.kingdee.change(func() {
		f.kingdee.forms["BD_NEWSTAFF"] = []record{
			assignment,
			{"FSTAFFID": "6", "FDept.FNumber": "D2", "FUseOrgId.FNumber": "100", "FForbidStatus": "B"},
			{"FSTAFFID": "7", "FDept.FNumber": "D2", "FUseOrgId.FNumber": "200", "FForbidStatus": "A"}, // another department
		}
	})
	f.kingdee.takeWrites()
	f.organization(11).Active, f.organization(12).Active = false, false
	f.round()
	require.Equal(t, "还有 1 个下级部门、0 条任岗没有停用", f.requireTask(11, retrying, "waiting").LastErrorMessage)
	require.Equal(t, "还有 0 个下级部门、1 条任岗没有停用", f.requireTask(12, retrying, "waiting").LastErrorMessage)
	require.Empty(t, f.kingdee.takeWrites())

	f.kingdee.change(func() { assignment["FForbidStatus"] = forbidden })
	f.round()
	f.round() // the parent looked before its child was disabled
	f.requireTask(11, success, "")
	f.requireTask(12, success, "")
	require.Equal(t, forbidden, f.kingdee.department(11)["FForbidStatus"])
	require.Equal(t, forbidden, f.kingdee.department(12)["FForbidStatus"])
	require.Equal(t, "A", f.kingdee.department(13)["FForbidStatus"])

	f.organization(11).Active, f.organization(11).Name = true, "重新启用"
	f.round()
	got := f.kingdee.department(11)
	require.Equal(t, []string{"A", "重新启用", audited}, []string{got["FForbidStatus"], got["FName"], got["FDocumentStatus"]})
}

func TestDepartmentReopenedWithTheSameName(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.round()
	f.organization(11).Active = false
	f.round()
	f.kingdee.takeWrites()
	f.organization(11).Active = true
	f.round()
	f.requireTask(11, success, "")
	require.Len(t, f.kingdee.takeWrites(), 1)
	require.Equal(t, "A", f.kingdee.department(11)["FForbidStatus"])
}

func TestDisabledDepartmentUnknownToKingdee(t *testing.T) {
	// A closed department needs neither a mapping nor its parent.
	f := newDepartments(t, closed(dept(11, 1, "D1")), closed(dept(12, 99, "D2")))
	require.NoError(t, f.db.Unscoped().Where("1 = 1").Delete(&integrationModel.KingdeeLingxingMapping{}).Error)
	f.round()
	f.requireTask(11, success, "")
	f.requireTask(12, success, "")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestMissingDepartmentIsNotDisabled(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 1, "D2"))
	f.round()
	f.kingdee.takeWrites()
	all := f.organizations
	f.organizations = all[:2]
	f.round()
	f.requireTask(12, manual, "source_missing")
	f.organizations = append(all[:2:2], virtual(dept(12, 1, "D2")))
	f.round()
	f.requireTask(12, manual, "source_missing")
	require.Empty(t, f.kingdee.takeWrites())
	require.Equal(t, "A", f.kingdee.department(12)["FForbidStatus"])

	f.organizations = all
	f.round()
	f.requireTask(12, success, "")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestUnusableSourceData(t *testing.T) {
	nameless := dept(12, 1, "D2")
	nameless.Name = ""
	f := newDepartments(t, dept(11, 99, "D1"), nameless)
	f.round()
	f.requireTask(11, manual, "parent_missing")
	f.requireTask(12, manual, "source_invalid")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestSameNumberInAnotherOrganization(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.add("7", "D1", "别的部门", "", "200", "")
	f.round()
	f.requireTask(11, success, "")
	id := f.kingdee.department(11)["FDEPTID"]
	require.NotEqual(t, "7", id)
	f.kingdee.takeWrites()
	f.organization(11).Active = false
	f.round()
	f.requireTask(11, success, "")
	require.Equal(t, []string{"Forbid " + id}, f.kingdee.takeWrites())
}

func TestExistingDepartmentWithoutSourceID(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "d'1"))
	f.kingdee.add("7", "D'1", "部门D1", "", "100", "")
	f.round()
	require.Contains(t, f.requireTask(11, manual, "target_exists").LastErrorMessage, "hr-check --compare")
	require.Empty(t, f.kingdee.takeWrites())
}

// Kingdee's own number differs, so only place and name show that a new
// department would be a second one.
func TestExistingDepartmentWithAnotherNumber(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 11, "D2"), dept(13, 1, "D3"))
	f.kingdee.add("7", "BM01", "部门D1", "", "100", "11")
	f.kingdee.add("8", "BM02", "部门D2", "BM01", "100", "")
	f.kingdee.add("9", "BM03", "部门D3", "BM01", "100", "") // under another parent
	f.kingdee.add("10", "BM04", "部门D3", "", "200", "")    // in another organization
	f.kingdee.add("11", "BM05", "部门D3", "", "100", "")["FForbidStatus"] = forbidden
	f.kingdee.add("12", "BM06", "部门D3", "", "100", "99") // another Beisen department
	f.round()
	require.Contains(t, f.requireTask(12, manual, "target_exists").LastErrorMessage, "BM02")
	f.requireTask(13, success, "")
}

func TestNumberOfAClosedDepartmentIsReused(t *testing.T) {
	f := newDepartments(t, closed(dept(11, 1, "D1")), dept(12, 1, "D1"))
	f.kingdee.add("7", "D1", "旧部门", "", "100", "11")
	f.round()
	message := f.requireTask(12, manual, "target_exists").LastErrorMessage
	require.Contains(t, message, "北森 ID 11")
	require.NotContains(t, message, "hr-check")
}

func TestRepeatedSourceID(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.add("7", "D1", "部门D1", "", "100", "11")
	f.kingdee.add("8", "D2", "部门D2", "", "100", "11")
	f.round()
	f.requireTask(11, manual, "target_repeated")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestDepartmentMovesToAnotherCompany(t *testing.T) {
	f := newDepartments(t, company(2, 1, "SZ"), dept(11, 1, "D1"))
	f.mapCompany("SZ", "200")
	f.round()
	f.kingdee.takeWrites()
	f.organization(11).ParentOID = 2
	f.round()
	f.requireTask(11, manual, "organization_changed")
	require.Empty(t, f.kingdee.takeWrites())
}

func TestDeletedDuringTheTask(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.refuseSubmit = true
	f.round()
	f.requireTask(11, manual, "rejected:11")
	f.kingdee.change(func() { f.kingdee.refuseSubmit, f.kingdee.forms = false, map[string][]record{} })
	f.retry(11)
	f.round()
	f.requireTask(11, manual, "target_missing")
}

func TestLostReplyCreatesOneDepartment(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.kingdee.dropCreates = true
	f.round()
	f.round()
	f.requireTask(11, success, "")
	require.Equal(t, audited, f.kingdee.department(11)["FDocumentStatus"])
}

func TestHalfOfTheDepartmentsDisabled(t *testing.T) {
	f := newDepartments(t)
	for i := range int64(20) {
		f.organizations = append(f.organizations, dept(11+i, 1, "D"+string(rune('A'+i))))
	}
	f.round()
	f.kingdee.takeWrites()
	for i := range int64(10) {
		f.organization(11 + i).Active = false
	}
	f.round()
	require.Empty(t, f.kingdee.takeWrites())
	require.NoError(t, hub.ApproveRemovals(f.db, Flows(), departmentFlow, 10, 1, time.Now()))
	f.round()
	require.Len(t, f.kingdee.takeWrites(), 10)
	for i := range int64(20) {
		want := "A"
		if i < 10 {
			want = forbidden
		}
		require.Equal(t, want, f.kingdee.department(11 + i)["FForbidStatus"])
	}
}

func TestMissingSourceFieldHoldsTheFlow(t *testing.T) {
	f := newFixture(t, "{}", departmentFlow)
	f.organizations = []beisen.Organization{company(1, 0, "ROOT"), dept(11, 1, "D1")}
	f.mapCompany("ROOT", "100")
	f.round()
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.First(&flow).Error)
	require.NotNil(t, flow.HoldUntil)
	require.Contains(t, flow.HoldReason, "北森 ID 字段")
	require.Zero(t, f.kingdee.calls)
}

// Wrong companyTypes would turn every company into a department.
func TestNoCompanyStopsThePoll(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"))
	f.organizations[0].BroadType = "7"
	require.Equal(t, 1, f.runner.Tick(time.Now()))
	f.runner.Wait()
	var flow integrationModel.HubFlow
	require.NoError(t, f.db.First(&flow).Error)
	require.Equal(t, integrationModel.HubPollFailed, flow.LastPollStatus)
	require.Contains(t, flow.LastPollMessage, "companyTypes")
	var tasks int64
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Count(&tasks).Error)
	require.Zero(t, tasks)
}
