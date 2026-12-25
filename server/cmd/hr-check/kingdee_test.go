package main

import (
	"bytes"
	"context"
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
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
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
	require.NoError(t, compare(context.Background(), &output, source, target, hr.DefaultFields(), dir, testNow))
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
	fields := hr.DefaultFields()
	fields.CompanyTypes = []string{"77"}
	dir := filepath.Join(t.TempDir(), "report")
	err := compare(context.Background(), &bytes.Buffer{}, source, &fakeTarget{}, fields, dir, testNow)
	var public publicError
	require.ErrorAs(t, err, &public)
	require.ErrorContains(t, err, "companyTypes")
	require.NoFileExists(t, filepath.Join(dir, "departments.csv"))
}

func TestCompareUsesTheConnectionsBeisenIDField(t *testing.T) {
	client := func(extra string) *kingdee.HTTPClient {
		return kingdee.NewHTTPClient(integrationModel.KingdeeLingxingConfig{ExtraConfigJSON: extra}, nil)
	}
	fields := withBeisenID(hr.DefaultFields(), client(`{"beisenIdField":"F_BS_ID"}`))
	require.Equal(t, "F_BS_ID", fields.Department.SourceField)
	require.Equal(t, "F_BS_ID", fields.Employee.SourceField)
	require.Equal(t, hr.DefaultFields(), withBeisenID(hr.DefaultFields(), client("")), "before the field exists")
}
