package hr

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/stretchr/testify/require"
)

// fakeTarget answers queries by form and records the field lists.
type fakeTarget struct {
	rows    map[string][][]any
	queries []kingdee.BillQuery
}

func (f *fakeTarget) Query(_ context.Context, q kingdee.BillQuery) ([][]any, error) {
	f.queries = append(f.queries, q)
	return f.rows[q.FormID], nil
}

func TestLoadWithoutSourceField(t *testing.T) {
	target := &fakeTarget{rows: map[string][][]any{
		"BD_Empinfo":    {{json.Number("100"), "K1", "E1", "测试甲", "A", "C"}, {json.Number("101"), "K2", nil, "测试乙", "B", "A"}},
		"BD_Department": {{json.Number("7"), "D7", "硬件部", "D1", "ORG1", "A"}},
	}}
	fields := DefaultFields()
	employees, err := Load(context.Background(), target, fields.Employee, "")
	require.NoError(t, err)
	require.Equal(t, []Item{{ID: "100", Number: "K1", StaffNumber: "E1", Name: "测试甲", Audited: true}, {ID: "101", Number: "K2", Name: "测试乙", Disabled: true}}, employees)
	departments, err := Load(context.Background(), target, fields.Department, "")
	require.NoError(t, err)
	require.Equal(t, []Item{{ID: "7", Number: "D7", Name: "硬件部", ParentNumber: "D1", Org: "ORG1"}}, departments)
	require.Equal(t, []kingdee.BillQuery{
		{FormID: "BD_Empinfo", FieldKeys: "FID,FNumber,FStaffNumber,FName,FForbidStatus,FDocumentStatus", OrderString: "FID ASC"},
		{FormID: "BD_Department", FieldKeys: "FDEPTID,FNumber,FName,FParentID.FNumber,FUseOrgId.FNumber,FForbidStatus,FDocumentStatus", OrderString: "FDEPTID ASC"},
	}, target.queries)

	fields.Employee.SourceField = "F_ABC_BeisenId"
	target.rows["BD_Empinfo"] = [][]any{{json.Number("100"), "K1", "E1", "测试甲", "A", "C", "55"}}
	employees, err = Load(context.Background(), target, fields.Employee, "")
	require.NoError(t, err)
	require.Equal(t, "55", employees[0].SourceID)
	require.True(t, strings.HasSuffix(target.queries[2].FieldKeys, ",F_ABC_BeisenId"))
}

func TestFieldsFile(t *testing.T) {
	fields := DefaultFields()
	require.Equal(t, []string{"1"}, fields.CompanyTypes)
	require.Empty(t, fields.LeftStatuses, "nobody has left until the codes are confirmed")
	raw, err := os.ReadFile("kingdee-fields.json")
	require.NoError(t, err)
	read := func(old, new string) error {
		require.Contains(t, string(raw), old)
		path := filepath.Join(t.TempDir(), "fields.json")
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), old, new, 1)), 0o600))
		_, err := ReadFields(path)
		return err
	}
	require.NoError(t, read(`"FNumber"`, `"FBillNo"`))
	require.NoError(t, read(`"sourceField": ""`, `"sourceField": "F_ABC_BeisenId"`))
	for old, new := range map[string]string{
		`"companyTypes"`:            `"typo"`,
		`["1"]`:                     `[]`,
		`"leftStatuses": []`:        `"leftStatuses": [""]`,
		`"FLinkObject.FNumber"`:     `""`,
		`"FStartDate"`:              `"FStart Date"`,
		`"FName"`:                   `"FName;--"`,
		`"FParentID.FNumber"`:       `"FParentID."`,
		`"FDEPTID"`:                 `""`,
		`"BD_Department"`:           `""`,
		`"BD_Empinfo"`:              `"BD_Empinfo' OR"`,
		`"staffNumberField": "FSta`: `"orgField": "FSta`,
		`"sourceField": ""`:         `"sourceField": "F_X;"`,
	} {
		require.Error(t, read(old, new), old)
	}
	require.NoError(t, read("{\n", "\uFEFF{\n")) // Notepad adds a byte order mark
	_, err = ReadFields(filepath.Join(t.TempDir(), "none.json"))
	require.Error(t, err)
}

func TestLoadReadsStatusAndRelations(t *testing.T) {
	fields := DefaultFields()
	target := &fakeTarget{rows: map[string][][]any{
		"BD_Department": {{json.Number("7"), "D7", "硬件部", "D1", "ORG1", "B", "C", "11"}, {json.Number("8"), "D8", "软件部", nil, "ORG1", "A", "A", nil}},
		"BD_NEWSTAFF":   {{json.Number("5"), "R5", "任岗", "ORG1", "A", "C", "D7", "P1", "K1"}},
	}}
	departments, err := Load(context.Background(), target, fields.Department.WithSource("F_BS_ID"), "FNumber = 'D7'")
	require.NoError(t, err)
	require.Equal(t, []Item{
		{ID: "7", Number: "D7", Name: "硬件部", ParentNumber: "D1", Org: "ORG1", SourceID: "11", Audited: true, Disabled: true},
		{ID: "8", Number: "D8", Name: "软件部", Org: "ORG1"},
	}, departments)
	assignments, err := Load(context.Background(), target, fields.Assignment, "")
	require.NoError(t, err)
	require.Equal(t, []Item{{ID: "5", Number: "R5", Name: "任岗", DepartmentNumber: "D7", PositionNumber: "P1", Org: "ORG1", EmployeeNumber: "K1", Audited: true}}, assignments)
	require.Equal(t, []kingdee.BillQuery{
		{FormID: "BD_Department", FieldKeys: "FDEPTID,FNumber,FName,FParentID.FNumber,FUseOrgId.FNumber,FForbidStatus,FDocumentStatus,F_BS_ID", FilterString: "FNumber = 'D7'", OrderString: "FDEPTID ASC"},
		{FormID: "BD_NEWSTAFF", FieldKeys: "FSTAFFID,FNumber,FName,FUseOrgId.FNumber,FForbidStatus,FDocumentStatus,FDept.FNumber,FPosition.FNumber,FEmpInfoId.FNumber", OrderString: "FSTAFFID ASC"},
	}, target.queries)
	require.Equal(t, "F_X", FormFields{SourceField: "F_X"}.WithSource("F_BS_ID").SourceField, "the file wins")
}

// Files written for the first hr-check have no assignments and no status of
// departments. They must stay usable.
func TestOlderFieldsFile(t *testing.T) {
	var file map[string]any
	require.NoError(t, json.Unmarshal(defaultFieldFile, &file))
	delete(file, "assignment")
	delete(file, "position")
	delete(file, "user")
	delete(file, "leftStatuses")
	department := file["department"].(map[string]any)
	for _, added := range []string{"createOrgField", "documentStatusField", "createDefaults"} {
		require.Contains(t, department, added)
		delete(department, added)
	}
	old, err := json.Marshal(file)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "fields.json")
	require.NoError(t, os.WriteFile(path, old, 0o600))
	fields, err := ReadFields(path)
	require.NoError(t, err)
	require.Equal(t, DefaultFields().Assignment, fields.Assignment)
	require.Equal(t, DefaultFields().Position, fields.Position)
	require.Equal(t, DefaultFields().User, fields.User)
	require.Empty(t, fields.LeftStatuses)
	require.Empty(t, fields.Department.DocumentStatusField)
}

func TestAssignmentFields(t *testing.T) {
	for _, field := range []string{"FDept.FNumber", "FPosition.FNumber", "FSTAFFID"} {
		path := filepath.Join(t.TempDir(), "fields.json")
		require.Contains(t, string(defaultFieldFile), field)
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(defaultFieldFile), field, "", 1)), 0o600))
		_, err := ReadFields(path)
		require.ErrorContains(t, err, "assignment", field)
	}
}

func TestPositionFields(t *testing.T) {
	for old, new := range map[string]string{
		`"departmentField": "FDept.FNumber"`: `"departmentField": ""`,
		`"departmentField"`:                  `"parentField": "FX", "departmentField"`,
		`"nameField": "FName"`:               `"nameField": ""`,
	} {
		file := string(defaultFieldFile)
		at := strings.Index(file, `"position": {`)
		require.Positive(t, at)
		require.Contains(t, file[at:], old)
		path := filepath.Join(t.TempDir(), "fields.json")
		require.NoError(t, os.WriteFile(path, []byte(file[:at]+strings.Replace(file[at:], old, new, 1)), 0o600))
		_, err := ReadFields(path)
		require.ErrorContains(t, err, "position", old)
	}
}
