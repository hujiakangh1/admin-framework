package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

var testNow = time.Date(2026, 12, 25, 10, 0, 0, 0, transport.ChinaTime)

// fakeSource answers from fixed data and records the calls.
type fakeSource struct {
	organizations   []beisen.Organization
	current, latest []beisen.Employee
	everybody       []beisen.Employee   // of every employment type, nil: like current
	employments     []beisen.Employment // all records of everybody
	newest          []beisen.Employment // the newest main record of everybody
	positions       []beisen.Position
	fail            string
	calls           []string
}

func (f *fakeSource) called(name string) error {
	f.calls = append(f.calls, name)
	if f.fail == name {
		return transport.WithClass(transport.ClassTransient, errors.New("network_error: "+name+" failed"))
	}
	return nil
}

func (f *fakeSource) TestConnection(context.Context) error { return f.called("connection") }
func (f *fakeSource) Organizations(context.Context, time.Time) ([]beisen.Organization, error) {
	return f.organizations, f.called("organizations")
}
func (f *fakeSource) Employees(_ context.Context, _ time.Time, latest bool) ([]beisen.Employee, error) {
	if latest {
		return f.latest, f.called("latest")
	}
	return f.current, f.called("employees")
}
func (f *fakeSource) AllEmployees(context.Context, time.Time) ([]beisen.Employee, error) {
	if f.everybody == nil {
		return f.current, f.called("everybody")
	}
	return f.everybody, f.called("everybody")
}
func (f *fakeSource) Employments(_ context.Context, ids []int64, latestOnly bool) ([]beisen.Employment, error) {
	records := f.employments
	name := "employments"
	if latestOnly {
		records, name = f.newest, "newest"
	}
	var found []beisen.Employment
	for _, record := range records {
		for _, id := range ids {
			if record.UserID == id {
				found = append(found, record)
			}
		}
	}
	return found, f.called(name)
}
func (f *fakeSource) Positions(context.Context, []string) ([]beisen.Position, error) {
	return f.positions, f.called("positions")
}

func staff(id int64, name, number string, department int64, position string) beisen.Employee {
	return beisen.Employee{Name: name, Employment: beisen.Employment{UserID: id, JobNumber: number, DepartmentOID: department, PositionOID: position,
		Status: "3", StatusText: "正式", EmployType: "0", EmployTypeText: "内部员工", ServiceType: "0", ServiceTypeText: "主职"}}
}

func testSource() *fakeSource {
	a, b, c := staff(1, "测试甲", "PRIV-1", 11, "p-1"), staff(2, "测试乙", "PRIV-1", 11, "p-2"), staff(3, "测试丙", "PRIV-3", 12, "")
	c.Status, c.StatusText, c.EmployType, c.EmployTypeText = "2", "", "2", "实习生"
	second := a.Employment
	second.ServiceType, second.ServiceTypeText = "1", "兼职"
	return &fakeSource{
		organizations: []beisen.Organization{
			{OID: 9, BroadType: "1", BroadTypeText: "机构", Active: true}, {OID: 11, BroadType: "2", BroadTypeText: "部门", Active: true},
			{OID: 12, BroadType: "2", BroadTypeText: "部门", Active: true, Virtual: true}, {OID: 13, BroadType: "2", BroadTypeText: "部门"},
		},
		current: []beisen.Employee{a, b, c}, latest: []beisen.Employee{a, b, c},
		employments: []beisen.Employment{a.Employment, a.Employment, second, b.Employment, c.Employment},
		newest:      []beisen.Employment{a.Employment, b.Employment, c.Employment},
		positions:   []beisen.Position{{OID: "p-1"}},
	}
}

func runProbe(t *testing.T, source *fakeSource, user int64) (string, error) {
	t.Helper()
	var output bytes.Buffer
	err := probe(context.Background(), &output, source, []int{0, 2}, user, testNow)
	require.NotContains(t, output.String(), "测试甲")
	require.NotContains(t, output.String(), "PRIV-")
	return output.String(), err
}

func TestProbeReportsCodesWithoutNames(t *testing.T) {
	output, err := runProbe(t, testSource(), 0)
	require.NoError(t, err)
	for _, line := range []string{
		"组织 4 个，其中停用 1 个、虚拟 1 个",
		"组织大类：2 部门 3 个；1 机构 1 个",
		"在职 3 人",
		"人员状态：3 正式 2 人；2（没有返回含义）1 人",
		"雇佣类型：0 内部员工 2 人；2 实习生 1 人",
		"缺工号 0 人、缺姓名 0 人、缺部门 0 人、缺职位 1 人；重复工号 1 个",
		"任职类型：0 主职 3 人；1 兼职 1 人",
		"有主职以外任职的 1 人",
		"用到 2 个职位，查不到 1 个",
		"用到的职位中，北森标为停用的 1 个",
		"当前部门与最新部门不同的 0 人",
		"请准备一名下月生效的调动人员",
	} {
		require.Contains(t, output, line)
	}
}

func TestProbeShowsPendingTransfers(t *testing.T) {
	source := testSource()
	source.latest[0].DepartmentOID, source.newest[0].DepartmentOID = 12, 12
	output, err := runProbe(t, source, 1)
	require.NoError(t, err)
	require.Contains(t, output, "当前部门与最新部门不同的 1 人")
	require.NotContains(t, output, "请准备一名")
	require.Contains(t, output, "当前部门 ID 11，最新部门 ID 12，人员状态 3 正式，最后工作日：没有")
}

func TestProbeShowsALeaver(t *testing.T) {
	source := testSource()
	source.newest = append(source.newest, beisen.Employment{UserID: 4, DepartmentOID: 11, Status: "8", StatusText: "离职", LastWorkDate: time.Date(2026, 11, 30, 0, 0, 0, 0, transport.ChinaTime)})
	output, err := runProbe(t, source, 4)
	require.NoError(t, err)
	require.Contains(t, output, "不在在职名单，最新部门 ID 11，人员状态 8 离职，最后工作日：2026-11-30")

	output, err = runProbe(t, testSource(), 99)
	require.NoError(t, err)
	require.Contains(t, output, "北森查不到 UserID 99")
}

func TestProbeStopsAtTheFirstFailure(t *testing.T) {
	source := testSource()
	source.fail = "employees"
	output, err := runProbe(t, source, 0)
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, output, "暂时性错误，可以稍后重试")
	require.Contains(t, output, "network_error: employees failed")
	require.Equal(t, []string{"connection", "organizations", "everybody", "employees"}, source.calls)
}

func TestProbeShowsEmploymentTypesLeftOut(t *testing.T) {
	source := testSource()
	external := staff(5, "测试戊", "PRIV-5", 11, "p-1")
	external.EmployType, external.EmployTypeText = "1", "外部人员"
	source.everybody = append(slices.Clone(source.current), external)
	output, err := runProbe(t, source, 0)
	require.NoError(t, err)
	require.Contains(t, output, "连接配置的雇佣类型：0、2")
	require.Contains(t, output, "不限雇佣类型时：0 内部员工 2 人；1 外部人员 1 人；2 实习生 1 人")
	require.Contains(t, output, "没有包含的类型：1。需要同步就加到连接配置里")
	require.Contains(t, output, "在职 3 人")

	output, err = runProbe(t, testSource(), 0)
	require.NoError(t, err)
	require.NotContains(t, output, "没有包含的类型")
}

func TestProbeWithoutAnUnfilteredList(t *testing.T) {
	source := testSource()
	source.fail = "everybody"
	output, err := runProbe(t, source, 0)
	require.NoError(t, err) // not needed for the other steps
	require.Contains(t, output, "看不到连接配置以外的雇佣类型")
	require.Contains(t, output, "在职 3 人")

	source = testSource()
	source.everybody = source.current[:2] // Beisen applied a default filter
	output, err = runProbe(t, source, 0)
	require.NoError(t, err)
	require.Contains(t, output, "上一步的雇佣类型不完整")
}
