package hr

import (
	"encoding/json"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/stretchr/testify/require"
)

func company(oid, parent int64, code string) beisen.Organization {
	return beisen.Organization{OID: oid, ParentOID: parent, Code: code, Name: "机构" + code, BroadType: "1", Active: true}
}

func dept(oid, parent int64, code string) beisen.Organization {
	return beisen.Organization{OID: oid, ParentOID: parent, Code: code, Name: "部门" + code, BroadType: "2", Active: true}
}

func virtual(o beisen.Organization) beisen.Organization {
	o.Virtual = true
	return o
}

func closed(o beisen.Organization) beisen.Organization {
	o.Active = false
	return o
}

func TestDepartments(t *testing.T) {
	root := company(1, 0, "ROOT")
	for name, tc := range map[string]struct {
		in   []beisen.Organization
		want []Department
	}{
		"companies and virtual ones are not listed": {
			[]beisen.Organization{root, dept(11, 1, "D1"), virtual(dept(12, 11, "V")), dept(13, 12, "D3")},
			[]Department{
				{OID: 11, Code: "D1", Name: "部门D1", Companies: []string{"ROOT"}, Active: true},
				{OID: 13, Code: "D3", Name: "部门D3", ParentOID: 11, Companies: []string{"ROOT"}, Active: true},
			},
		},
		"parents come first": {
			[]beisen.Organization{dept(13, 12, "D3"), dept(12, 11, "D2"), dept(11, 1, "D1"), root},
			[]Department{
				{OID: 11, Code: "D1", Name: "部门D1", Companies: []string{"ROOT"}, Active: true},
				{OID: 12, Code: "D2", Name: "部门D2", ParentOID: 11, Companies: []string{"ROOT"}, Active: true},
				{OID: 13, Code: "D3", Name: "部门D3", ParentOID: 12, Companies: []string{"ROOT"}, Active: true},
			},
		},
		"nearest company first": {
			// 9 has no code, so it cannot be mapped.
			[]beisen.Organization{company(1, 77, "ROOT"), company(9, 1, ""), company(2, 9, "SZ"), dept(10, 1, "D0"), company(3, 10, "GZ"), dept(11, 2, "D1"), dept(12, 3, "D2")},
			[]Department{
				{OID: 10, Code: "D0", Name: "部门D0", Companies: []string{"ROOT"}, Active: true},
				{OID: 11, Code: "D1", Name: "部门D1", Companies: []string{"SZ", "ROOT"}, Active: true},
				{OID: 12, Code: "D2", Name: "部门D2", Companies: []string{"GZ", "ROOT"}, Active: true},
			},
		},
		"broken parents": {
			[]beisen.Organization{root, dept(11, 99, "D1"), dept(12, 13, "D2"), dept(13, 12, "D3"), dept(14, 11, "D4")},
			[]Department{
				{OID: 11, Code: "D1", Name: "部门D1", Active: true, Problem: ParentMissing},
				{OID: 12, Code: "D2", Name: "部门D2", Active: true, Problem: ParentMissing},
				{OID: 13, Code: "D3", Name: "部门D3", Active: true, Problem: ParentMissing},
				{OID: 14, Code: "D4", Name: "部门D4", Active: true, Problem: ParentMissing},
			},
		},
		"disabled": {
			[]beisen.Organization{root, closed(dept(11, 1, "D1"))},
			[]Department{{OID: 11, Code: "D1", Name: "部门D1", Companies: []string{"ROOT"}}},
		},
	} {
		t.Run(name, func(t *testing.T) { require.Equal(t, tc.want, Departments(tc.in, []string{"1"})) })
	}
}

func person(id, department int64, position string) beisen.Employee {
	return beisen.Employee{Name: "测试员工", Employment: beisen.Employment{UserID: id, JobNumber: "GH-0099", DepartmentOID: department, PositionOID: position}}
}

func TestUsedPositions(t *testing.T) {
	organizations := []beisen.Organization{
		company(1, 0, "ROOT"), dept(11, 1, "D1"), dept(12, 11, "D2"),
		virtual(dept(13, 11, "V")), virtual(dept(14, 13, "V")), // below 11
		virtual(dept(15, 1, "V")),                              // below the company
		virtual(dept(16, 17, "V")), virtual(dept(17, 16, "V")), // a circle
	}
	got := UsedPositions(organizations, []beisen.Employee{
		person(501, 11, "P1"), person(502, 11, "P1"), person(503, 12, "P1"), person(504, 11, "P2"),
		person(505, 14, "P3"), person(506, 13, "P1"),
		person(507, 11, ""), person(508, 0, "P1"), person(509, 1, "P1"), person(510, 15, "P1"), person(511, 16, "P1"), person(512, 99, "P1"),
	}, []string{"1"})
	require.Equal(t, []Position{
		{DepartmentOID: 11, PositionOID: "P1", Active: true}, {DepartmentOID: 12, PositionOID: "P1", Active: true},
		{DepartmentOID: 11, PositionOID: "P2", Active: true}, {DepartmentOID: 11, PositionOID: "P3", Active: true},
	}, got)
}

// The payloads are stored, so a field added here must be checked against the
// design first.
func TestPayloadsHoldNoPersonalData(t *testing.T) {
	for payload, want := range map[any][]string{
		&Department{Problem: "x"}: {"oid", "code", "name", "parentOid", "companies", "active", "problem"},
		&Position{Problem: "x"}:   {"departmentOid", "positionOid", "name", "active", "problem"},
	} {
		encoded, err := json.Marshal(payload)
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(encoded, &fields))
		var names []string
		for name := range fields {
			names = append(names, name)
		}
		require.ElementsMatch(t, want, names)
	}
}
