package main

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/stretchr/testify/require"
)

// short keeps result, Beisen ID, Kingdee ID and note.
func short(kind string, lines [][]string) (kept [][4]string) {
	at := 0
	for i, column := range headers[kind] {
		if column == targetIDColumn {
			at = i
		}
	}
	for _, line := range lines {
		kept = append(kept, [4]string{line[0], line[1], line[at], line[len(line)-2]})
	}
	return kept
}

func TestComparePositions(t *testing.T) {
	departments := []hr.Item{{Number: "D1", Name: "研发部", Org: "100", SourceID: "11"}, {Number: "D2", Name: "市场部", Org: "100"}, {Number: "D1", Name: "别的", Org: "200", SourceID: "15"}}
	source := []hr.Position{
		{DepartmentOID: 11, PositionOID: "a", Name: "工程师(高级)"}, {DepartmentOID: 11, PositionOID: "b", Name: "经理"}, {DepartmentOID: 11, PositionOID: "c", Name: "助理"},
		{DepartmentOID: 11, PositionOID: "d", Name: "新岗位"}, {DepartmentOID: 12, PositionOID: "a", Name: "专员"}, {DepartmentOID: 11, PositionOID: "e"}, {DepartmentOID: 11, PositionOID: "f", Name: "顾问"},
	}
	item := func(id, name, department, org, sourceID string) hr.Item {
		return hr.Item{ID: id, Name: name, DepartmentNumber: department, Org: org, SourceID: sourceID}
	}
	closed := item("9", "新岗位", "D1", "100", "")
	closed.Disabled = true
	lines := comparePositions(source, map[int64]string{11: "研发部", 12: "市场部"}, []hr.Item{
		item("1", "工程师（高级）", "D1", "100", ""), item("2", "旧名称", "D1", "100", "11:b"), item("3", "助理", "D1", "100", ""), item("4", "助理", "D1", "100", ""),
		item("5", "专员", "D2", "100", ""), item("6", "新岗位", "D1", "200", ""), item("7", "顾问", "D1", "100", "11:zz"), closed,
	}, departments)
	for _, line := range lines {
		require.Len(t, line, len(headers[positionReport]))
	}
	const repeated = "同一部门有多个同名岗位，请只保留或确认其中一个"
	require.Equal(t, [][4]string{
		{conflict, "11:c", "3", repeated}, {conflict, "11:c", "4", repeated},
		{conflict, "11:f", "7", "金蝶这条资料已写了另一个北森 ID"},
		{suggested, "11:a", "1", ""},
		{onlyBeisen, "11:d", "", ""}, // the one in organization 200 belongs to another department
		{onlyBeisen, "12:a", "", "部门在金蝶还没有北森 ID，请先写入部门再对照"},
		{onlyBeisen, "11:e", "", "北森查不到这个职位，或它没有名称"},
		{onlyKingdee, "", "5", "部门还没有北森 ID，或在几个组织里不同"}, {onlyKingdee, "", "6", ""}, {onlyKingdee, "", "9", "金蝶已禁用"},
		{matched, "11:b", "2", ""},
	}, short(positionReport, lines))
}

func TestCompareAssignments(t *testing.T) {
	employees := []hr.Item{{Number: "K1", SourceID: "1"}, {Number: "K2", SourceID: "2"}, {Number: "K3"}, {Number: "K4", SourceID: "4"}}
	departments := []hr.Item{{Number: "D1", Name: "研发部", SourceID: "11"}}
	positions := []hr.Item{{Number: "P1", Name: "工程师", SourceID: "11:a"}}
	person := func(id int64, position string) hr.Employee {
		return hr.Employee{UserID: id, DepartmentOID: 11, PositionOID: position}
	}
	item := func(id, employee, sourceID string, disabled bool) hr.Item {
		return hr.Item{ID: id, EmployeeNumber: employee, DepartmentNumber: "D1", PositionNumber: "P1", SourceID: sourceID, Disabled: disabled}
	}
	lines := compareAssignments([]hr.Employee{person(1, "a"), person(2, "a"), person(3, "a"), person(4, "a"), person(5, "")}, nil, nil, []hr.Item{
		item("1", "K1", "", false), item("2", "K1", "", true), item("3", "K2", "2:11:a", false), item("4", "K3", "", false),
		item("5", "K4", "", false), item("6", "K4", "", false),
	}, employees, departments, positions)
	const repeated = "同一个人有多条相同的任岗，请只保留或确认其中一条"
	require.Equal(t, [][4]string{
		{conflict, "4:11:a", "5", repeated}, {conflict, "4:11:a", "6", repeated},
		{suggested, "1:11:a", "1", ""},
		{onlyBeisen, "3:11:a", "", "员工或岗位在金蝶还没有北森 ID，请先写入再对照"},
		{onlyKingdee, "", "4", "员工或岗位还没有北森 ID"},
		{matched, "2:11:a", "3", ""},
	}, short(assignmentReport, lines))
	for _, line := range lines {
		require.Len(t, line, len(headers[assignmentReport]))
	}
}

// The way to go: departments and employees, then positions, then assignments.
func TestCompareStampAndCompareAgain(t *testing.T) {
	source := &fakeSource{
		organizations: []beisen.Organization{{OID: 9, Code: "R", Name: "集团", BroadType: "1", Active: true}, {OID: 11, ParentOID: 9, Code: "D1", Name: "研发部", BroadType: "2", Active: true}},
		current:       []beisen.Employee{staff(1, "测试甲", "K1", 11, "a")},
		positions:     []beisen.Position{{OID: "a", Name: "工程师", Active: true}},
	}
	// The order of the fields is the one of hr.Load; the Beisen ID comes last
	// except for assignments, which end with the employee.
	account := &fakeAccount{fakeTarget: fakeTarget{rows: map[string][][]any{
		"BD_Department": {{"7", "D1", "研发部", "", "100", "A", "C", ""}},
		"BD_Empinfo":    {{"8", "K1", "K1", "测试甲", "A", "C", ""}},
		"HR_ORG_HRPOST": {{"5", "P1", "工程师", "100", "A", "C", "D1", ""}},
		"BD_NEWSTAFF":   {{"6", "R1", "测试甲", "100", "A", "C", "D1", "P1", "", "K1"}},
	}}}
	round := func(reports ...string) string {
		dir := filepath.Join(t.TempDir(), "report")
		var out bytes.Buffer
		require.NoError(t, compare(context.Background(), &out, source, account, stampFields(), dir, testNow), out.String())
		for _, report := range reports {
			lines := readAll(t, filepath.Join(dir, report))
			require.Equal(t, suggested, lines[1][0], report)
			lines[1][len(lines[1])-1] = "是"
			for i := range lines[1] {
				lines[1][i] = plainCell(lines[1][i])
			}
			edited := t.TempDir()
			require.NoError(t, writeReport(edited, report, lines[0], lines[1:]))
			s, err := readReport(filepath.Join(edited, report))
			require.NoError(t, err)
			require.NoError(t, stamp(context.Background(), &out, account, stampFields(), s), out.String())
		}
		return out.String()
	}
	require.Contains(t, round(departmentReport, employeeReport), "岗位、任岗：还不能对照")
	require.Contains(t, round(positionReport), "任岗：还不能对照")
	require.Equal(t, "11:a", account.rows["HR_ORG_HRPOST"][0][7])
	out := round()
	require.Contains(t, out, "任岗：冲突 0、建议对应 1")
	require.NotContains(t, out, "测试甲")
}
