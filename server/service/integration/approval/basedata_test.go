package approval

import (
	"context"
	"errors"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// fakeDirectory answers from maps, or with fail.
type fakeDirectory struct {
	employees, departments map[string]string
	fail                   error
	calls                  int
}

func (d *fakeDirectory) EmployeeNumber(_ context.Context, openID string) (string, error) {
	d.calls++
	return d.employees[openID], d.fail
}

func (d *fakeDirectory) DepartmentName(_ context.Context, id string) (string, error) {
	d.calls++
	return d.departments[id], d.fail
}

// fakeKingdee answers queries by form.
type fakeKingdee struct {
	rows    map[string][][]any
	fail    error
	queries []kingdee.BillQuery
}

func (k *fakeKingdee) Query(_ context.Context, query kingdee.BillQuery) ([][]any, error) {
	k.queries = append(k.queries, query)
	return k.rows[query.FormID], k.fail
}

func addMapping(t *testing.T, db *gorm.DB, kind, source, target string, active bool) {
	t.Helper()
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingMapping{
		MappingType: kind, SourceSystem: integrationModel.SystemTypeFeishu, SourceCode: source,
		TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: target, ProfileID: integration.DefaultProfileID, IsActive: active,
	}).Error)
}

// named is a row of a form whose columns are ID, number, name, forbidden and
// audited.
func named(number, name, forbidden, status string) []any {
	return []any{"1", number, name, forbidden, status}
}

func lookUp(t *testing.T, db *gorm.DB, target *fakeKingdee, kind, name string) (string, *Problem) {
	t.Helper()
	code, problem, err := NewBaseData(db, &fakeDirectory{}, target).Named(context.Background(), kind, name)
	require.NoError(t, err)
	return code, problem
}

func TestNamedUsesTheMappingFirst(t *testing.T) {
	db := testDB(t)
	addMapping(t, db, "expense_item", "差旅费", "6601", true)
	addMapping(t, db, "expense_item", "招待费", "6602", false)
	addMapping(t, db, "supplier", "会议费", "S01", true)
	target := &fakeKingdee{rows: map[string][][]any{"BD_Expense": {named("7702", "招待费", "A", "C"), named("7703", "会议费", "A", "C")}}}

	code, problem := lookUp(t, db, target, KindExpenseItem, "差旅费")
	require.Nil(t, problem)
	require.Equal(t, "6601", code)
	require.Empty(t, target.queries)
	code, _ = lookUp(t, db, target, KindExpenseItem, "招待费")
	require.Equal(t, "7702", code)
	code, _ = lookUp(t, db, target, KindExpenseItem, "会议费")
	require.Equal(t, "7703", code)
}

func TestNamedMatchesTheExactName(t *testing.T) {
	db := testDB(t)
	target := &fakeKingdee{rows: map[string][][]any{
		"BD_Expense": {named("6601", "差旅'费", "A", "C")},
		"BD_Supplier": {
			named("S01", "甲公司", "A", "C"), named("S01", "甲公司", "A", "C"),
			named("S02", "乙公司", "A", "C"), named("S03", "乙公司", "A", "C"), named("S02", "乙公司", "A", "C"),
			named("S04", "丙公司", "B", "C"), named("S05", "丙公司", "A", "B"),
			named("S06", "ABC", "A", "C"), named("", "丁公司", "A", "C"),
		},
	}}
	code, problem := lookUp(t, db, target, KindExpenseItem, "差旅'费")
	require.Nil(t, problem)
	require.Equal(t, "6601", code)
	require.Equal(t, []kingdee.BillQuery{{FormID: "BD_Expense", FieldKeys: "FEXPID,FNumber,FName,FForbidStatus,FDocumentStatus", FilterString: "FName = '差旅''费'", OrderString: "FEXPID ASC"}}, target.queries)

	code, problem = lookUp(t, db, target, KindSupplier, "甲公司")
	require.Nil(t, problem)
	require.Equal(t, "S01", code)
	require.Equal(t, "FSupplierId,FNumber,FName,FForbidStatus,FDocumentStatus", target.queries[1].FieldKeys)

	code, problem = lookUp(t, db, target, KindSupplier, "乙公司")
	require.Empty(t, code)
	require.Equal(t, &Problem{Code: "target_repeated", Message: "金蝶里有多个供应商叫“乙公司”（S02、S03）。请在“基础资料映射”中新增：类型 供应商，来源系统 飞书，来源编码 乙公司"}, problem)
	for _, name := range []string{"丙公司", "abc", "丁公司"} {
		code, problem = lookUp(t, db, target, KindSupplier, name)
		require.Empty(t, code)
		require.Equal(t, &Problem{Code: "mapping_missing", Message: "金蝶里没有叫“" + name + "”的供应商（须已审核、未禁用）。请在“基础资料映射”中新增：类型 供应商，来源系统 飞书，来源编码 " + name}, problem)
	}
	_, problem = lookUp(t, db, target, KindExpenseItem, "会议费")
	require.Contains(t, problem.Message, "类型 费用项目，来源系统 飞书，来源编码 会议费")
}

func TestDepartmentFromTheForm(t *testing.T) {
	db := testDB(t)
	addMapping(t, db, "department", "od-1", "D01", true)
	addMapping(t, db, "department", "财务部", "D02", true)
	department := func(number, name string) []any { return []any{"1", number, name, "", "ORG", "A", "C"} }
	target := &fakeKingdee{rows: map[string][][]any{"BD_Department": {department("D03", "行政部"), department("D04", "市场部"), department("D05", "市场部")}}}
	directory := &fakeDirectory{departments: map[string]string{"od-1": "行政部", "od-2": "财务部", "od-3": "行政部", "od-4": "市场部", "od-5": "法务部"}}
	find := func(id string) (string, string, *Problem) {
		code, name, problem, err := NewBaseData(db, directory, target).Department(context.Background(), id)
		require.NoError(t, err)
		return code, name, problem
	}
	code, _, problem := find("od-1")
	require.Nil(t, problem)
	require.Equal(t, "D01", code)
	require.Zero(t, directory.calls)
	code, name, _ := find("od-2")
	require.Equal(t, []string{"D02", "财务部"}, []string{code, name})
	require.Empty(t, target.queries)
	code, name, _ = find("od-3")
	require.Equal(t, []string{"D03", "行政部"}, []string{code, name})

	_, _, problem = find("od-4")
	require.Equal(t, &Problem{Code: "target_repeated", Message: "金蝶里有多个部门叫“市场部”（D04、D05）。请在“基础资料映射”中新增：类型 部门，来源系统 飞书，来源编码 市场部（只对应这一个飞书部门时填 od-4）"}, problem)
	_, _, problem = find("od-5")
	require.Equal(t, "mapping_missing", problem.Code)
	require.Contains(t, problem.Message, "法务部")
	require.Contains(t, problem.Message, "od-5")

	directory.fail = &transport.Error{Class: transport.ClassRejected, Code: 40004, Err: errors.New("remote_error: private")}
	_, _, problem = find("od-6")
	require.Equal(t, &Problem{Code: "mapping_missing", Message: "飞书不提供部门 od-6 的名称（错误码 40004）。请把它加入应用的通讯录权限范围，或在“基础资料映射”中新增：类型 部门，来源系统 飞书，来源编码 od-6"}, problem)
	directory.fail = transport.WithClass(transport.ClassConnection, errors.New("configuration_error: x"))
	_, _, problem, err := NewBaseData(db, directory, target).Department(context.Background(), "od-6")
	require.Nil(t, problem)
	require.Equal(t, directory.fail, err)
}

func TestEmployee(t *testing.T) {
	directory := &fakeDirectory{employees: map[string]string{"ou_1": "E001"}}
	data := NewBaseData(testDB(t), directory, &fakeKingdee{})
	code, problem, err := data.Employee(context.Background(), "ou_1")
	require.NoError(t, err)
	require.Nil(t, problem)
	require.Equal(t, "E001", code)

	_, problem, err = data.Employee(context.Background(), "ou_2")
	require.NoError(t, err)
	require.Equal(t, &Problem{Code: "employee_missing", Message: "读不到员工的工号：飞书里没有填写，或应用没有 contact:user.employee_number:read 权限（飞书用户 ou_2）"}, problem)

	directory.fail = &transport.Error{Class: transport.ClassRejected, Code: 41050, Err: errors.New("remote_error: private")}
	_, problem, err = data.Employee(context.Background(), "ou_3")
	require.NoError(t, err)
	require.Equal(t, &Problem{Code: "employee_missing", Message: "飞书不提供这个员工的资料（错误码 41050），可能已离职，或不在应用的通讯录权限范围（飞书用户 ou_3）"}, problem)
}

func TestPostedDepartment(t *testing.T) {
	posting := func(forbidden, department string) []any {
		return []any{"1", "N1", "x", "ORG", forbidden, "C", department, "P1"}
	}
	for name, test := range map[string]struct {
		rows    [][]any
		code    string
		problem *Problem
	}{
		"one":               {[][]any{posting("A", "D01"), posting("B", "D02")}, "D01", nil},
		"same department":   {[][]any{posting("A", "D01"), posting("A", "D01")}, "D01", nil},
		"none":              {nil, "", &Problem{Code: "department_missing", Message: "员工 E001 在金蝶没有启用的任岗，不知道属于哪个部门"}},
		"only disabled":     {[][]any{posting("B", "D01")}, "", &Problem{Code: "department_missing", Message: "员工 E001 在金蝶没有启用的任岗，不知道属于哪个部门"}},
		"without a code":    {[][]any{posting("A", "")}, "", &Problem{Code: "department_missing", Message: "员工 E001 在金蝶没有启用的任岗，不知道属于哪个部门"}},
		"other departments": {[][]any{posting("A", "D02"), posting("A", "D01")}, "", &Problem{Code: "department_missing", Message: "员工 E001 在金蝶的任岗属于多个部门（D01、D02），不知道用哪一个"}},
	} {
		target := &fakeKingdee{rows: map[string][][]any{"BD_NEWSTAFF": test.rows}}
		code, problem, err := NewBaseData(testDB(t), &fakeDirectory{}, target).PostedDepartment(context.Background(), "E001")
		require.NoError(t, err, name)
		require.Equal(t, test.code, code, name)
		require.Equal(t, test.problem, problem, name)
		require.Equal(t, "FEmpInfoId.FNumber = 'E001'", target.queries[0].FilterString)
	}
}

func TestLookupsAreRememberedAndFailuresAreNot(t *testing.T) {
	ctx := context.Background()
	target := &fakeKingdee{rows: map[string][][]any{"BD_Expense": {named("6601", "差旅费", "A", "C")}}}
	directory := &fakeDirectory{employees: map[string]string{"ou_1": "E001"}, departments: map[string]string{"od-1": "x"}}
	data := NewBaseData(testDB(t), directory, target)
	target.fail = transport.WithClass(transport.ClassTransient, errors.New("network_error: x"))
	_, _, err := data.Named(ctx, KindExpenseItem, "差旅费")
	require.Equal(t, target.fail, err)
	target.fail = nil
	for range 3 {
		code, problem, err := data.Named(ctx, KindExpenseItem, "差旅费")
		require.NoError(t, err)
		require.Nil(t, problem)
		require.Equal(t, "6601", code)
		_, problem, err = data.Named(ctx, KindSupplier, "差旅费")
		require.NoError(t, err)
		require.Equal(t, "mapping_missing", problem.Code)
		_, _, err = data.Employee(ctx, "ou_1")
		require.NoError(t, err)
		_, problem, err = data.PostedDepartment(ctx, "E001")
		require.NoError(t, err)
		require.NotNil(t, problem)
		_, name, problem, err := data.Department(ctx, "od-1")
		require.NoError(t, err)
		require.NotNil(t, problem)
		require.Equal(t, "x", name)
	}
	require.Len(t, target.queries, 5) // two for the item, one each for the others
	require.Equal(t, 2, directory.calls)
}

func TestLookupErrorsKeepTheirClass(t *testing.T) {
	ctx := context.Background()
	for _, class := range []transport.Class{transport.ClassConnection, transport.ClassTransient} {
		fail := transport.WithClass(class, errors.New("x"))
		data := NewBaseData(testDB(t), &fakeDirectory{fail: fail}, &fakeKingdee{fail: fail})
		_, problem, err := data.Named(ctx, KindSupplier, "a")
		require.Nil(t, problem)
		require.Equal(t, fail, err)
		_, problem, err = data.PostedDepartment(ctx, "a")
		require.Nil(t, problem)
		require.Equal(t, fail, err)
		_, problem, err = data.Employee(ctx, "a")
		require.Nil(t, problem)
		require.Equal(t, fail, err)
	}
	db := testDB(t)
	require.NoError(t, db.Migrator().DropTable(&integrationModel.KingdeeLingxingMapping{}))
	_, problem, err := NewBaseData(db, &fakeDirectory{}, &fakeKingdee{}).Named(ctx, KindSupplier, "a")
	require.Error(t, err)
	require.Nil(t, problem)
}
