package main

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/stretchr/testify/require"
)

// brief keeps what identifies a row: result, Beisen ID, Kingdee ID.
func brief(rows []row) [][3]string {
	list := [][3]string{}
	for _, r := range rows {
		list = append(list, [3]string{r.Result, r.SourceID, r.KingdeeID})
	}
	return list
}

func TestCompareEmployees(t *testing.T) {
	one := func(id int64, name, number string) []beisen.Employee {
		return []beisen.Employee{staff(id, name, number, 11, "")}
	}
	for name, tc := range map[string]struct {
		source []beisen.Employee
		target []kingdeeItem
		want   [][3]string
		note   string
	}{
		"same Beisen ID": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", Number: "K9", Name: "甲", SourceID: "1"}},
			[][3]string{{matched, "1", "100"}}, ""},
		"same Beisen ID, other name": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", Number: "E1", Name: "乙", SourceID: "1"}},
			[][3]string{{matched, "1", "100"}}, "姓名不同"},
		"Beisen ID used twice": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", Number: "E1", Name: "甲", SourceID: "1"}, {ID: "101", Number: "E2", Name: "甲", SourceID: "1"}},
			[][3]string{{conflict, "1", "100"}, {conflict, "1", "101"}}, "同一个北森 ID"},
		"number and name": {one(1, " 甲（一）", "E1 "), []kingdeeItem{{ID: "100", Number: "K9", StaffNumber: "E1", Name: "甲(一)"}},
			[][3]string{{suggested, "1", "100"}}, ""},
		"falls back to the employee number": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", Number: "E1", Name: "甲"}},
			[][3]string{{suggested, "1", "100"}}, ""},
		"other name": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", StaffNumber: "E1", Name: "乙"}},
			[][3]string{{conflict, "1", "100"}}, "姓名不同"},
		"other case": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", StaffNumber: "e1", Name: "甲"}},
			[][3]string{{conflict, "1", "100"}}, "大小写"},
		"taken by another Beisen ID": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", StaffNumber: "E1", Name: "甲", SourceID: "8"}},
			[][3]string{{conflict, "1", "100"}}, "另一个北森 ID"},
		"repeated in Beisen": {append(one(1, "甲", "E1"), one(2, "乙", "E1")...), []kingdeeItem{{ID: "100", StaffNumber: "E1", Name: "甲"}},
			[][3]string{{conflict, "1", ""}, {conflict, "2", ""}, {conflict, "", "100"}}, "重复"},
		"repeated in Kingdee": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", StaffNumber: "E1", Name: "甲"}, {ID: "101", StaffNumber: "E1", Name: "甲"}},
			[][3]string{{conflict, "1", ""}, {conflict, "", "100"}, {conflict, "", "101"}}, "重复"},
		"only Beisen":            {one(1, "甲", "E1"), nil, [][3]string{{onlyBeisen, "1", ""}}, ""},
		"only Beisen, no number": {one(1, "甲", ""), nil, [][3]string{{onlyBeisen, "1", ""}}, "缺工号"},
		"only Kingdee":           {nil, []kingdeeItem{{ID: "100", Number: "E1", Name: "甲"}}, [][3]string{{onlyKingdee, "", "100"}}, "雇佣类型不在连接配置里"},
		"only Kingdee, disabled": {nil, []kingdeeItem{{ID: "100", Number: "E1", Name: "甲", Disabled: true}}, [][3]string{{onlyKingdee, "", "100"}}, "已禁用"},
		"suggested, disabled": {one(1, "甲", "E1"), []kingdeeItem{{ID: "100", Number: "E1", Name: "甲", Disabled: true}},
			[][3]string{{suggested, "1", "100"}}, "已禁用"},
	} {
		t.Run(name, func(t *testing.T) {
			rows := compareEmployees(tc.source, tc.target)
			require.Equal(t, tc.want, brief(rows))
			if tc.note == "" {
				require.Empty(t, rows[0].Note)
			} else {
				require.Contains(t, rows[0].Note, tc.note)
			}
		})
	}
}

func TestCompareEmployeesPutsWorkFirst(t *testing.T) {
	source := []beisen.Employee{staff(1, "甲", "E1", 11, ""), staff(2, "乙", "E2", 11, ""), staff(3, "丙", "E3", 11, ""), staff(4, "丁", "E4", 11, "")}
	target := []kingdeeItem{{ID: "101", Number: "E1", Name: "甲", SourceID: "1"}, {ID: "102", Number: "E2", Name: "乙"}, {ID: "103", Number: "E3", Name: "别人"}, {ID: "109", Number: "E9", Name: "戊"}}
	require.Equal(t, [][3]string{{conflict, "3", "103"}, {suggested, "2", "102"}, {onlyBeisen, "4", ""}, {onlyKingdee, "", "109"}, {matched, "1", "101"}}, brief(compareEmployees(source, target)))
}

func department(id, parent int64, code, name string) beisen.Organization {
	return beisen.Organization{OID: id, ParentOID: parent, Code: code, Name: name, BroadType: "2", Active: true}
}

func company(id, parent int64, code string) beisen.Organization {
	o := department(id, parent, code, "公司"+code)
	o.BroadType = "1"
	return o
}

func TestCompareDepartments(t *testing.T) {
	disabled := func(o beisen.Organization) beisen.Organization { o.Active = false; return o }
	virtual := func(o beisen.Organization) beisen.Organization { o.Virtual = true; return o }
	for name, tc := range map[string]struct {
		source []beisen.Organization
		target []kingdeeItem
		want   [][3]string
		note   string
	}{
		"same Beisen ID": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "X", Name: "研发一部", SourceID: "11"}},
			[][3]string{{matched, "11", "7"}}, "名称不同"},
		"code, name and parent": {[]beisen.Organization{department(11, 1, "D1", "研发部"), department(12, 11, "D2", "硬件部")},
			[]kingdeeItem{{ID: "7", Number: "D1", Name: "研发部"}, {ID: "8", Number: "D2", Name: "硬件部", ParentNumber: "D1"}},
			[][3]string{{suggested, "11", "7"}, {suggested, "12", "8"}}, ""},
		"other name": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "市场部"}},
			[][3]string{{conflict, "11", "7"}}, "名称不同"},
		"other parent": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部", ParentNumber: "D0"}, {ID: "6", Number: "D0", Name: "总部"}},
			[][3]string{{conflict, "11", "7"}, {onlyKingdee, "", "6"}}, "上级不同"},
		"other case": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "d1", Name: "研发部"}},
			[][3]string{{conflict, "11", "7"}}, "大小写"},
		"repeated code": {[]beisen.Organization{department(11, 1, "D1", "研发部"), department(12, 1, "D1", "市场部")}, nil,
			[][3]string{{conflict, "11", ""}, {conflict, "12", ""}}, "重复"},
		"other code, same path": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "BM01", Name: "研发部"}},
			[][3]string{{suggested, "11", "7"}}, "编码不同"},
		"same path twice in Kingdee": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "BM01", Name: "研发部"}, {ID: "8", Number: "BM02", Name: "研发部"}},
			[][3]string{{onlyBeisen, "11", ""}, {onlyKingdee, "", "7"}, {onlyKingdee, "", "8"}}, ""},
		"same name in two companies": {[]beisen.Organization{company(2, 1, "C2"), department(11, 1, "D1", "财务部"), department(12, 2, "D2", "财务部")}, []kingdeeItem{{ID: "7", Number: "BM01", Name: "财务部"}},
			[][3]string{{onlyBeisen, "11", ""}, {onlyBeisen, "12", ""}, {onlyKingdee, "", "7"}}, ""},
		"virtual parent is skipped": {[]beisen.Organization{virtual(department(10, 1, "V", "虚拟中心")), department(11, 10, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部"}},
			[][3]string{{suggested, "11", "7"}}, ""},
		"rows of several organizations": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部", Org: "100"}, {ID: "8", Number: "D1", Name: "研发部", Org: "200"}},
			[][3]string{{suggested, "11", "7、8"}}, "金蝶 2 个组织各有一条，请确认是同一个部门"},
		"disabled copy comes first": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部", Org: "100", Disabled: true}, {ID: "8", Number: "D1", Name: "研发部", Org: "200"}},
			[][3]string{{suggested, "11", "8"}}, "另有已禁用的 7（组织 100）"},
		"same code, other departments": {[]beisen.Organization{department(11, 1, "D1", "财务部"), department(12, 1, "D2", "人事部")}, []kingdeeItem{{ID: "7", Number: "01", Name: "财务部", Org: "100"}, {ID: "8", Number: "01", Name: "人事部", Org: "200"}},
			[][3]string{{suggested, "11", "7"}, {suggested, "12", "8"}}, "请核对机构"},
		"code of two other departments": {[]beisen.Organization{department(11, 1, "01", "财务部")}, []kingdeeItem{{ID: "7", Number: "01", Name: "财务部", Org: "100"}, {ID: "8", Number: "01", Name: "人事部", Org: "200"}},
			[][3]string{{conflict, "11", ""}, {conflict, "", "7"}, {conflict, "", "8"}}, "编码重复：北森 1 个、金蝶 2 个"},
		"copies with other Beisen IDs": {[]beisen.Organization{department(11, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部", Org: "100", SourceID: "11"}, {ID: "8", Number: "D1", Name: "研发部", Org: "200", SourceID: "12"}},
			[][3]string{{onlyKingdee, "", "8"}, {matched, "11", "7"}}, "编码重复"},
		"parent of the same organization": {[]beisen.Organization{department(10, 1, "A", "研发中心"), department(11, 10, "D1", "测试组")},
			[]kingdeeItem{{ID: "1", Number: "A", Name: "市场中心", Org: "100"}, {ID: "2", Number: "A", Name: "研发中心", Org: "200"}, {ID: "7", Number: "D1", Name: "测试组", ParentNumber: "A", Org: "200"}},
			[][3]string{{conflict, "10", ""}, {conflict, "", "1"}, {conflict, "", "2"}, {suggested, "11", "7"}}, "重复"},
		"parent missing in Beisen": {[]beisen.Organization{department(11, 99, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部"}},
			[][3]string{{conflict, "11", "7"}}, "上级不同"},
		"disabled and unknown to Kingdee": {[]beisen.Organization{disabled(department(11, 1, "D1", "旧部门"))}, nil, [][3]string{}, ""},
		"disabled but in Kingdee": {[]beisen.Organization{disabled(department(11, 1, "D1", "旧部门"))}, []kingdeeItem{{ID: "7", Number: "D1", Name: "旧部门"}},
			[][3]string{{suggested, "11", "7"}}, "北森已停用"},
		"code reused after closing": {[]beisen.Organization{disabled(department(11, 1, "D1", "旧部门")), department(12, 1, "D1", "研发部")}, []kingdeeItem{{ID: "7", Number: "D1", Name: "研发部"}},
			[][3]string{{suggested, "12", "7"}}, ""},
		"no code": {[]beisen.Organization{department(11, 1, "", "研发部")}, nil, [][3]string{{onlyBeisen, "11", ""}}, "缺编码"},
	} {
		t.Run(name, func(t *testing.T) {
			source := append([]beisen.Organization{company(1, 0, "ROOT")}, tc.source...)
			rows := compareDepartments(source, tc.target, []string{"1"})
			require.Equal(t, tc.want, brief(rows))
			if len(rows) == 0 {
				return
			}
			if tc.note == "" {
				require.Empty(t, rows[0].Note)
			} else {
				require.Contains(t, rows[0].Note, tc.note)
			}
		})
	}
}

func TestDepartmentPathsAreShown(t *testing.T) {
	source := []beisen.Organization{company(1, 0, "ROOT"), department(11, 1, "D1", "研发部"), department(12, 11, "D2", "硬件部"), department(13, 12, "D3", "测试组")}
	target := []kingdeeItem{{ID: "9", Number: "D3", Name: "测试组", ParentNumber: "D2"}, {ID: "8", Number: "D2", Name: "硬件部", ParentNumber: "D1"}, {ID: "7", Number: "D1", Name: "研发部", ParentNumber: "D3"}}
	rows := compareDepartments(source, target, []string{"1"}) // the Kingdee parents form a loop
	require.Len(t, rows, 3)
	for _, r := range rows {
		if r.SourceID == "13" {
			require.Equal(t, "研发部/硬件部", r.SourceParent)
			require.Contains(t, r.KingdeeParent, "硬件部")
		}
	}
}

func TestDepartmentRowsShowTheirOrganization(t *testing.T) {
	source := []beisen.Organization{company(1, 0, "ROOT"), company(2, 1, "SH"), department(11, 2, "SH-CW", "财务部")}
	rows := compareDepartments(source, []kingdeeItem{{ID: "7", Number: "BM01", Name: "财务部", Org: "SZ"}}, []string{"1"})
	require.Len(t, rows, 1)
	require.Equal(t, "公司SH", rows[0].SourceCompany)
	require.Equal(t, "SZ", rows[0].KingdeeOrg)
	require.Equal(t, "编码不同，上级和名称相同，请核对机构和组织", rows[0].Note)
}
