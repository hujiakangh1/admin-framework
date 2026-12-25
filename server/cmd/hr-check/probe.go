package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// mainService is the documented code of a main employment.
const mainService = "0"

// hrSource is the part of the Beisen client this tool uses. All of it reads.
type hrSource interface {
	TestConnection(ctx context.Context) error
	Organizations(ctx context.Context, day time.Time) ([]beisen.Organization, error)
	Employees(ctx context.Context, day time.Time, latest bool) ([]beisen.Employee, error)
	AllEmployees(ctx context.Context, day time.Time) ([]beisen.Employee, error)
	Employments(ctx context.Context, userIDs []int64, latestOnly bool) ([]beisen.Employment, error)
	Positions(ctx context.Context, oids []string) ([]beisen.Position, error)
}

// coded counts people or organizations per code.
type coded struct {
	order  []string
	counts map[string]int
	texts  map[string]string
}

func (c *coded) add(code, text string) {
	if c.counts == nil {
		c.counts, c.texts = map[string]int{}, map[string]string{}
	}
	if c.counts[code] == 0 {
		c.order = append(c.order, code)
	}
	c.counts[code]++
	c.texts[code] = cmp.Or(c.texts[code], text)
}

func (c *coded) print(unit string) string {
	slices.SortStableFunc(c.order, func(a, b string) int {
		return cmp.Or(cmp.Compare(c.counts[b], c.counts[a]), cmp.Compare(a, b))
	})
	var parts []string
	for _, code := range c.order {
		parts = append(parts, fmt.Sprintf("%s%d %s", codeText(code, c.texts[code]), c.counts[code], unit))
	}
	return strings.Join(parts, "；")
}

// codeText ends with a separator, ready for the next word.
func codeText(code, text string) string {
	code = cmp.Or(code, "空")
	if text == "" {
		return code + "（没有返回含义）"
	}
	return code + " " + text + " "
}

// probe answers what the Beisen documents leave open. It prints counts and
// codes, never names or job numbers. employTypes are those of the connection.
func probe(ctx context.Context, out io.Writer, source hrSource, employTypes []int, userID int64, now time.Time) error {
	step := func(name string, check func() ([]string, error)) error {
		lines, err := check()
		if err != nil {
			fmt.Fprintf(out, "[失败] %s：%s：%v\n", name, classText(err), err)
			return errStepFailed
		}
		fmt.Fprintf(out, "[通过] %s\n", name)
		for _, line := range lines {
			fmt.Fprintf(out, "       %s\n", line)
		}
		return nil
	}

	var everybody, current []beisen.Employee
	for _, s := range []struct {
		name  string
		check func() ([]string, error)
	}{
		{"1 连接", func() ([]string, error) { return []string{"令牌和根组织正常"}, source.TestConnection(ctx) }},
		{"2 组织", func() ([]string, error) { return probeOrganizations(ctx, source, now) }},
		{"3 雇佣类型", func() (lines []string, err error) {
			everybody, lines = probeEmployTypes(ctx, source, employTypes, now)
			return lines, nil // the other steps work without it
		}},
		{"4 在职员工", func() (lines []string, err error) {
			current, err = source.Employees(ctx, now, false)
			lines = describeEmployees(current)
			if everybody != nil && isMissingSome(everybody, current) {
				lines = append(lines, "上一步的雇佣类型不完整：不限类型时，北森少返回了一部分人。请向北森核对全部类型")
			}
			return lines, err
		}},
		{"5 任职类型", func() ([]string, error) { return probeServiceTypes(ctx, source, current) }},
		{"6 职位", func() ([]string, error) { return probePositions(ctx, source, current) }},
		{"7 生效日", func() ([]string, error) { return probeTransfers(ctx, source, current, now) }},
	} {
		if err := step(s.name, s.check); err != nil {
			return err
		}
	}
	if userID == 0 {
		return nil
	}
	return step("8 指定人员", func() ([]string, error) { return probeUser(ctx, source, current, userID) })
}

func classText(err error) string {
	switch transport.ClassOf(err) {
	case transport.ClassConnection:
		return "连接或配置有问题"
	case transport.ClassRejected:
		return "对方拒绝了请求"
	case transport.ClassTransient:
		return "暂时性错误，可以稍后重试"
	}
	return "未分类的错误"
}

func probeOrganizations(ctx context.Context, source hrSource, now time.Time) ([]string, error) {
	organizations, err := source.Organizations(ctx, now)
	if err != nil {
		return nil, err
	}
	var types coded
	disabled, virtual := 0, 0
	for _, o := range organizations {
		types.add(o.BroadType, o.BroadTypeText)
		if !o.Active {
			disabled++
		}
		if o.Virtual {
			virtual++
		}
	}
	return []string{
		fmt.Sprintf("组织 %d 个，其中停用 %d 个、虚拟 %d 个", len(organizations), disabled, virtual),
		"组织大类：" + types.print("个"),
	}, nil
}

// probeEmployTypes asks for people of every employment type, because the
// connection's own list hides the types it leaves out. It returns nobody when
// Beisen refuses that.
func probeEmployTypes(ctx context.Context, source hrSource, configured []int, now time.Time) ([]beisen.Employee, []string) {
	included := map[string]bool{}
	var names []string
	for _, code := range configured {
		included[strconv.Itoa(code)] = true
		names = append(names, strconv.Itoa(code))
	}
	lines := []string{"连接配置的雇佣类型：" + strings.Join(names, "、")}
	everybody, err := source.AllEmployees(ctx, now)
	if err != nil {
		return nil, append(lines, fmt.Sprintf("看不到连接配置以外的雇佣类型，请向北森核对全部类型。不限类型查询失败：%s：%v", classText(err), err))
	}
	var types coded
	for _, e := range everybody {
		types.add(e.EmployType, e.EmployTypeText)
	}
	lines = append(lines, "不限雇佣类型时："+types.print("人"))
	var missing []string
	for _, code := range types.order {
		if !included[code] {
			missing = append(missing, cmp.Or(code, "空"))
		}
	}
	if len(missing) > 0 {
		lines = append(lines, fmt.Sprintf("没有包含的类型：%s。需要同步就加到连接配置里", strings.Join(missing, "、")))
	}
	return everybody, lines
}

// isMissingSome reports whether anybody in people is not in all.
func isMissingSome(all, people []beisen.Employee) bool {
	known := map[int64]bool{}
	for _, e := range all {
		known[e.UserID] = true
	}
	return slices.ContainsFunc(people, func(e beisen.Employee) bool { return !known[e.UserID] })
}

func describeEmployees(employees []beisen.Employee) []string {
	var statuses, employTypes coded
	var noNumber, noName, noDepartment, noPosition, repeated int
	numbers := map[string]int{}
	for _, e := range employees {
		statuses.add(e.Status, e.StatusText)
		employTypes.add(e.EmployType, e.EmployTypeText)
		if e.JobNumber == "" {
			noNumber++
		} else if numbers[e.JobNumber]++; numbers[e.JobNumber] == 2 {
			repeated++
		}
		if e.Name == "" {
			noName++
		}
		if e.DepartmentOID == 0 {
			noDepartment++
		}
		if e.PositionOID == "" {
			noPosition++
		}
	}
	return []string{
		fmt.Sprintf("在职 %d 人", len(employees)),
		"人员状态：" + statuses.print("人"),
		"雇佣类型：" + employTypes.print("人"),
		fmt.Sprintf("缺工号 %d 人、缺姓名 %d 人、缺部门 %d 人、缺职位 %d 人；重复工号 %d 个", noNumber, noName, noDepartment, noPosition, repeated),
	}
}

func probeServiceTypes(ctx context.Context, source hrSource, employees []beisen.Employee) ([]string, error) {
	var ids []int64
	for _, e := range employees {
		ids = append(ids, e.UserID)
	}
	records, err := source.Employments(ctx, ids, false)
	if err != nil {
		return nil, err
	}
	type personType struct {
		user int64
		code string
	}
	var types coded
	seen := map[personType]bool{} // the records include past ones
	others := map[int64]bool{}
	for _, record := range records {
		key := personType{record.UserID, record.ServiceType}
		if seen[key] {
			continue
		}
		seen[key] = true
		types.add(record.ServiceType, record.ServiceTypeText)
		if record.ServiceType != mainService {
			others[record.UserID] = true
		}
	}
	return []string{
		fmt.Sprintf("任职记录 %d 条，可能包含历史记录", len(records)),
		"任职类型：" + types.print("人"),
		fmt.Sprintf("有主职以外任职的 %d 人", len(others)),
	}, nil
}

func probePositions(ctx context.Context, source hrSource, employees []beisen.Employee) ([]string, error) {
	missing := map[string]bool{}
	var oids []string
	for _, e := range employees {
		if e.PositionOID != "" && !missing[e.PositionOID] {
			missing[e.PositionOID] = true
			oids = append(oids, e.PositionOID)
		}
	}
	positions, err := source.Positions(ctx, oids)
	if err != nil {
		return nil, err
	}
	closed := 0
	for _, position := range positions {
		delete(missing, position.OID)
		if !position.Active {
			closed++
		}
	}
	return []string{
		fmt.Sprintf("用到 %d 个职位，查不到 %d 个", len(oids), len(missing)),
		// Close to all of them means that the status is read wrongly.
		fmt.Sprintf("用到的职位中，北森标为停用的 %d 个", closed),
	}, nil
}

func probeTransfers(ctx context.Context, source hrSource, current []beisen.Employee, now time.Time) ([]string, error) {
	latest, err := source.Employees(ctx, now, true)
	if err != nil {
		return nil, err
	}
	departments := map[int64]int64{}
	for _, e := range latest {
		departments[e.UserID] = e.DepartmentOID
	}
	changed, unmatched := 0, len(latest)
	for _, e := range current {
		department, ok := departments[e.UserID]
		if !ok {
			unmatched++
			continue
		}
		unmatched--
		if department != e.DepartmentOID {
			changed++
		}
	}
	lines := []string{fmt.Sprintf("当前部门与最新部门不同的 %d 人", changed)}
	if unmatched > 0 {
		lines = append(lines, fmt.Sprintf("只出现在其中一份名单里的 %d 人", unmatched))
	}
	if changed == 0 {
		lines = append(lines, "没有样本，不能证明未来的调动不会提前返回。请准备一名下月生效的调动人员，再用 --user 核对")
	}
	return lines, nil
}

func probeUser(ctx context.Context, source hrSource, current []beisen.Employee, userID int64) ([]string, error) {
	records, err := source.Employments(ctx, []int64{userID}, true)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return []string{fmt.Sprintf("北森查不到 UserID %d", userID)}, nil
	}
	now := "不在在职名单"
	if i := slices.IndexFunc(current, func(e beisen.Employee) bool { return e.UserID == userID }); i >= 0 {
		now = fmt.Sprintf("当前部门 ID %d", current[i].DepartmentOID)
	}
	record, lastDay := records[0], "没有"
	if !record.LastWorkDate.IsZero() {
		lastDay = record.LastWorkDate.Format(time.DateOnly)
	}
	return []string{fmt.Sprintf("%s，最新部门 ID %d，人员状态 %s，最后工作日：%s", now, record.DepartmentOID, strings.TrimSpace(codeText(record.Status, record.StatusText)), lastDay)}, nil
}
