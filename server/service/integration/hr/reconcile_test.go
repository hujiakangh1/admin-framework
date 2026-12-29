package hr

import (
	"context"
	"slices"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
	"github.com/stretchr/testify/require"
)

// kinds runs one check now and returns what it found by business key.
func (f *fixture) kinds(flow string, now time.Time) map[string]string {
	f.t.Helper()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Update("last_poll_at", now).Error)
	fields := DefaultFields()
	fields.LeftStatuses = []string{leftStatus}
	checks := checksWith(fields)
	check := checks[slices.IndexFunc(checks, func(c reconcile.Check) bool { return c.Name == flow })]
	f.kingdee.takeWrites()
	result, err := check.Run(context.Background(), &reconcile.Sources{DB: f.db, Now: now})
	require.NoError(f.t, err)
	require.Empty(f.t, f.kingdee.takeWrites())
	kinds := map[string]string{}
	for _, d := range result.Differences {
		require.NotContains(f.t, kinds, d.BizKey)
		kinds[d.BizKey] = d.Kind
	}
	return kinds
}

func TestReconcileDepartments(t *testing.T) {
	f := newDepartments(t, dept(11, 1, "D1"), dept(12, 1, "D2"), dept(13, 1, "D3"), dept(14, 1, "D4"))
	f.round()
	f.organization(14).Active = false
	f.round()
	require.Empty(t, f.kinds(departmentFlow, time.Now()))

	f.kingdee.department(12)["FForbidStatus"] = forbidden
	f.kingdee.department(14)["FForbidStatus"] = "A"
	f.kingdee.department(13)[sourceField] = "wrong"
	f.kingdee.add("900", "X", "X", "", "100", "11")
	f.kingdee.add("901", "Y", "Y", "", "100", "")
	require.Equal(t, map[string]string{
		"11": reconcile.TargetRepeated, "12": reconcile.TargetDisabled, "13": reconcile.TargetMissing, "14": reconcile.TargetEnabled, "wrong": reconcile.SourceUnknown,
	}, f.kinds(departmentFlow, time.Now()))

	// What the task page shows already is left out.
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Where("biz_key = ?", "12").Update("status", integrationModel.HubStatusManual).Error)
	require.NotContains(t, f.kinds(departmentFlow, time.Now()), "12")

	f.kingdee.change(func() { f.kingdee.forms["BD_Department"] = nil })
	_, err := Checks()[0].Run(context.Background(), &reconcile.Sources{DB: f.db, Now: time.Now()})
	require.ErrorContains(t, err, "没有返回任何资料")
}

func TestReconcileEmployees(t *testing.T) {
	person := func(id int64, number string) beisen.Employee {
		return beisen.Employee{Employment: beisen.Employment{UserID: id, JobNumber: number, DepartmentOID: 11, PositionOID: "P1"}, Name: "N" + number}
	}
	f := newEmployees(t, person(501, "E1"), person(502, "E2"), person(503, "E3"))
	f.round()
	require.Empty(t, f.kinds(employeeFlow, time.Now()))

	f.kingdee.document("BD_NEWSTAFF", "501:11:P1")["FForbidStatus"] = forbidden
	f.kingdee.addTo("BD_NEWSTAFF", record{"FSTAFFID": "950", sourceField: "502:12:P2"})
	require.Equal(t, map[string]string{"501": reconcile.AssignmentMissing, "502": reconcile.AssignmentRepeated}, f.kinds(employeeFlow, time.Now()))

	f.leave(503, leftStatus, 3)
	f.round()
	require.NotContains(t, f.kinds(employeeFlow, time.Now()), "503", "the file stays open for a month")
	require.Equal(t, reconcile.TargetEnabled, f.kinds(employeeFlow, time.Now().AddDate(0, 0, archiveAfterDays+3))["503"])
}
