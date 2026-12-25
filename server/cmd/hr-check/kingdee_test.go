package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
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

func defaultFields(t *testing.T) fieldMap {
	t.Helper()
	fields, err := readFields("")
	require.NoError(t, err)
	return fields
}

func TestCompareWithoutSourceField(t *testing.T) {
	target := &fakeTarget{rows: map[string][][]any{
		"BD_Empinfo":    {{json.Number("100"), "K1", "E1", "测试甲", "A"}, {json.Number("101"), "K2", nil, "测试乙", "B"}},
		"BD_Department": {{json.Number("7"), "D7", "硬件部", "D1", "ORG1", "A"}},
	}}
	fields := defaultFields(t)
	employees, err := loadItems(context.Background(), target, fields.Employee)
	require.NoError(t, err)
	require.Equal(t, []kingdeeItem{{ID: "100", Number: "K1", StaffNumber: "E1", Name: "测试甲"}, {ID: "101", Number: "K2", Name: "测试乙", Disabled: true}}, employees)
	departments, err := loadItems(context.Background(), target, fields.Department)
	require.NoError(t, err)
	require.Equal(t, []kingdeeItem{{ID: "7", Number: "D7", Name: "硬件部", ParentNumber: "D1", Org: "ORG1"}}, departments)
	require.Equal(t, []kingdee.BillQuery{
		{FormID: "BD_Empinfo", FieldKeys: "FID,FNumber,FStaffNumber,FName,FForbidStatus", OrderString: "FID ASC"},
		{FormID: "BD_Department", FieldKeys: "FDEPTID,FNumber,FName,FParentID.FNumber,FUseOrgId.FNumber,FForbidStatus", OrderString: "FDEPTID ASC"},
	}, target.queries)

	fields.Employee.SourceField = "F_ABC_BeisenId"
	target.rows["BD_Empinfo"] = [][]any{{json.Number("100"), "K1", "E1", "测试甲", "A", "55"}}
	employees, err = loadItems(context.Background(), target, fields.Employee)
	require.NoError(t, err)
	require.Equal(t, "55", employees[0].SourceID)
	require.True(t, strings.HasSuffix(target.queries[2].FieldKeys, ",F_ABC_BeisenId"))
}

func TestFieldsFile(t *testing.T) {
	fields := defaultFields(t)
	require.Equal(t, []string{"1"}, fields.CompanyTypes)
	raw, err := os.ReadFile("kingdee-fields.json")
	require.NoError(t, err)
	read := func(old, new string) error {
		require.Contains(t, string(raw), old)
		path := filepath.Join(t.TempDir(), "fields.json")
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), old, new, 1)), 0o600))
		_, err := readFields(path)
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
	_, err = readFields(filepath.Join(t.TempDir(), "none.json"))
	require.Error(t, err)
}

func TestCompareNeverWrites(t *testing.T) {
	var kingdeeCalls, beisenCalls []string
	kingdeeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service := strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "Service.")+len("Service."):], ".common.kdsvc")
		kingdeeCalls = append(kingdeeCalls, service)
		if service == "LoginByAppSecret" {
			http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s"})
			fmt.Fprint(w, `{"LoginResultType":1}`)
			return
		}
		fmt.Fprint(w, `[]`)
	}))
	defer kingdeeServer.Close()
	beisenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		beisenCalls = append(beisenCalls, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		switch beisenCalls[len(beisenCalls)-1] {
		case "token":
			fmt.Fprint(w, `{"access_token":"t"}`)
		case "GetSubOrganizationTrees":
			fmt.Fprint(w, `{"code":"200","data":{"5":[{"oId":5,"code":"ROOT","name":"示例集团","broadType":"1","status":1},{"oId":6,"code":"D6","name":"研发部","pOIdOrgAdmin":5,"broadType":"2","status":1},{"oId":7,"name":"虚拟组","pOIdOrgAdmin":5,"broadType":"2","status":1,"isVirtualOrg":true},{"oId":8,"code":"D8","name":"旧部门","pOIdOrgAdmin":5,"broadType":"2","status":0}]}}`)
		default:
			fmt.Fprint(w, `{"code":"200","isLastData":true,"total":1,"data":[{"employeeInfo":{"userID":1,"name":"=测试甲"},"recordInfo":{"jobNumber":"E1"}}]}`)
		}
	}))
	defer beisenServer.Close()
	source := beisen.NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: beisenServer.URL, AppKey: "a", ExtraConfigJSON: `{"rootOrgId":5}`}, nil, transport.Credentials{AppSecret: "s"})
	target := kingdee.NewHTTPClient(integrationModel.KingdeeLingxingConfig{BaseURL: kingdeeServer.URL, AccountID: "acct", AppKey: "a"}, nil, transport.Credentials{Username: "u", AppSecret: "s"})

	dir := filepath.Join(t.TempDir(), "report")
	var output bytes.Buffer
	require.NoError(t, compare(context.Background(), &output, source, target, defaultFields(t), dir, testNow))
	require.Equal(t, []string{"token", "GetSubOrganizationTrees", "GetEmployeeOfOrganization"}, beisenCalls)
	require.Equal(t, []string{"LoginByAppSecret", "ExecuteBillQuery", "ExecuteBillQuery"}, kingdeeCalls)
	require.NotContains(t, output.String(), "测试甲")
	require.Contains(t, output.String(), "员工：冲突 0、建议对应 0、仅北森 1、仅金蝶 0、已对应 0")
	require.Contains(t, output.String(), "未列入：虚拟部门 1 个、北森已停用且金蝶没有的部门 1 个")
	require.Contains(t, output.String(), "不要放进代码仓库，不要外发，用完删除")
	for name, want := range map[string]string{"employees.csv": `"=""=测试甲"""`, "departments.csv": "研发部", "organizations.csv": "示例集团"} {
		content, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Contains(t, string(content), want)
	}
}

func TestCompareNeedsACompany(t *testing.T) {
	source := testSource()
	fields := defaultFields(t)
	fields.CompanyTypes = []string{"77"}
	dir := filepath.Join(t.TempDir(), "report")
	err := compare(context.Background(), &bytes.Buffer{}, source, &fakeTarget{}, fields, dir, testNow)
	var public publicError
	require.ErrorAs(t, err, &public)
	require.ErrorContains(t, err, "companyTypes")
	require.NoFileExists(t, filepath.Join(dir, "departments.csv"))
}
