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
		"BD_Empinfo":    {{json.Number("100"), "K1", "E1", "测试甲", "A"}, {json.Number("101"), "K2", nil, "测试乙", "B"}},
		"BD_Department": {{json.Number("7"), "D7", "硬件部", "D1", "ORG1", "A"}},
	}}
	fields := DefaultFields()
	employees, err := Load(context.Background(), target, fields.Employee, "")
	require.NoError(t, err)
	require.Equal(t, []Item{{ID: "100", Number: "K1", StaffNumber: "E1", Name: "测试甲"}, {ID: "101", Number: "K2", Name: "测试乙", Disabled: true}}, employees)
	departments, err := Load(context.Background(), target, fields.Department, "")
	require.NoError(t, err)
	require.Equal(t, []Item{{ID: "7", Number: "D7", Name: "硬件部", ParentNumber: "D1", Org: "ORG1"}}, departments)
	require.Equal(t, []kingdee.BillQuery{
		{FormID: "BD_Empinfo", FieldKeys: "FID,FNumber,FStaffNumber,FName,FForbidStatus", OrderString: "FID ASC"},
		{FormID: "BD_Department", FieldKeys: "FDEPTID,FNumber,FName,FParentID.FNumber,FUseOrgId.FNumber,FForbidStatus", OrderString: "FDEPTID ASC"},
	}, target.queries)

	fields.Employee.SourceField = "F_ABC_BeisenId"
	target.rows["BD_Empinfo"] = [][]any{{json.Number("100"), "K1", "E1", "测试甲", "A", "55"}}
	employees, err = Load(context.Background(), target, fields.Employee, "")
	require.NoError(t, err)
	require.Equal(t, "55", employees[0].SourceID)
	require.True(t, strings.HasSuffix(target.queries[2].FieldKeys, ",F_ABC_BeisenId"))
}

func TestFieldsFile(t *testing.T) {
	fields := DefaultFields()
	require.Equal(t, []string{"1"}, fields.CompanyTypes)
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
