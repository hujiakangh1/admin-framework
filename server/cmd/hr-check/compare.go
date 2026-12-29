package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
)

// Results in the order they are reported: what needs work comes first.
const (
	conflict    = "冲突"
	suggested   = "建议对应"
	onlyBeisen  = "仅北森"
	onlyKingdee = "仅金蝶"
	matched     = "已对应"
)

var results = []string{conflict, suggested, onlyBeisen, onlyKingdee, matched}

// row is one line of a report.
type row struct {
	Result, SourceID, SourceCode, SourceName, SourceParent string
	SourceCompany, KingdeeOrg                              string // departments only
	KingdeeID, KingdeeNumber, KingdeeName, KingdeeParent   string
	Note                                                   string
}

// entry is one side of a comparison.
type entry struct {
	id, number, name string
	parents          []string // names from the top down
	organization     string   // departments only: Beisen company or Kingdee organization
	disabled         bool
	sourceID         string // Kingdee only: the Beisen ID it already has
	note             string // Kingdee only
	done             bool
}

func (e *entry) parentKey() string { return pathKey(e.parents) }
func (e *entry) fullKey() string   { return pathKey(append(slices.Clone(e.parents), e.name)) }

func pathKey(names []string) string {
	var key strings.Builder
	for _, name := range names {
		key.WriteString(normalize(name))
		key.WriteByte(0)
	}
	return key.String()
}

// normalize makes names typed with different brackets equal.
func normalize(name string) string {
	return strings.NewReplacer("（", "(", "）", ")").Replace(strings.TrimSpace(name))
}

// fold matches numbers the way Kingdee's database may: ignoring case.
func fold(number string) string { return strings.ToLower(strings.TrimSpace(number)) }

// unknownParent stands for a parent that was not returned, so that the path
// neither looks complete nor matches.
func unknownParent(id string) string { return "?" + id }

// wording names the compared fields in notes.
type wording struct{ number, name string }

func compareEmployees(source []beisen.Employee, target []hr.Item) []row {
	var left, right []*entry
	for _, e := range source {
		left = append(left, &entry{id: strconv.FormatInt(e.UserID, 10), number: strings.TrimSpace(e.JobNumber), name: strings.TrimSpace(e.Name)})
	}
	for _, item := range target {
		right = append(right, &entry{id: item.ID, number: cmp.Or(item.StaffNumber, item.Number), name: item.Name, disabled: item.Disabled, sourceID: item.SourceID})
	}
	rows := match(left, right, wording{"工号", "姓名"}, false)
	for i := range rows {
		if rows[i].Result == onlyKingdee && rows[i].Note == "" {
			rows[i].Note = "北森在职名单里没有：可能已离职，也可能雇佣类型不在连接配置里"
		}
	}
	return rows
}

// compareDepartments leaves out companies, virtual organizations and disabled
// departments that Kingdee does not have.
func compareDepartments(source []beisen.Organization, target []hr.Item, companyTypes []string) []row {
	isCompany := func(o beisen.Organization) bool { return slices.Contains(companyTypes, o.BroadType) }
	byID := map[int64]beisen.Organization{}
	for _, o := range source {
		byID[o.OID] = o
	}
	var left []*entry
	for _, o := range source {
		if isCompany(o) || o.Virtual {
			continue
		}
		var parents []string
		var companyName string
		seen := map[int64]bool{o.OID: true}
		for id := o.ParentOID; id != 0 && !seen[id]; {
			seen[id] = true
			parent, ok := byID[id]
			if !ok {
				parents = append(parents, unknownParent(strconv.FormatInt(id, 10)))
				break
			}
			if isCompany(parent) {
				companyName = parent.Name
				break
			}
			if !parent.Virtual {
				parents = append(parents, parent.Name)
			}
			id = parent.ParentOID
		}
		slices.Reverse(parents)
		left = append(left, &entry{id: strconv.FormatInt(o.OID, 10), number: o.Code, name: o.Name, parents: parents, organization: companyName, disabled: !o.Active})
	}

	return match(left, departmentEntries(target), wording{"编码", "名称"}, true)
}

// match pairs Beisen with Kingdee entries: by Beisen ID, then by number, then
// with byPath by the names from the top down.
func match(left, right []*entry, words wording, byPath bool) []row {
	var rows []row
	emit := func(result string, l, r *entry, notes ...string) {
		line := row{Result: result}
		if l != nil {
			l.done = true
			line.SourceID, line.SourceCode, line.SourceName, line.SourceParent = l.id, l.number, l.name, strings.Join(l.parents, "/")
			line.SourceCompany = l.organization
			if l.disabled {
				notes = append(notes, "北森已停用")
			}
		}
		if r != nil {
			r.done = true
			line.KingdeeID, line.KingdeeNumber, line.KingdeeName, line.KingdeeParent = r.id, r.number, r.name, strings.Join(r.parents, "/")
			line.KingdeeOrg = r.organization
			if r.disabled {
				notes = append(notes, "金蝶已禁用")
			}
			if r.note != "" {
				notes = append(notes, r.note)
			}
		}
		line.Note = strings.Join(notes, "；")
		rows = append(rows, line)
	}

	bySourceID := map[string][]*entry{}
	for _, r := range right {
		if r.sourceID != "" {
			bySourceID[r.sourceID] = append(bySourceID[r.sourceID], r)
		}
	}
	for _, l := range left {
		switch found := bySourceID[l.id]; {
		case len(found) == 1 && normalize(l.name) == normalize(found[0].name):
			emit(matched, l, found[0])
		case len(found) == 1:
			emit(matched, l, found[0], words.name+"不同")
		default:
			for _, r := range found {
				emit(conflict, l, r, "金蝶有多条资料写了同一个北森 ID")
			}
		}
	}

	leftByNumber, rightByNumber := groupByNumber(left), groupByNumber(right)
	for _, l := range left {
		if l.done || l.number == "" {
			continue
		}
		same, found := leftByNumber[fold(l.number)], rightByNumber[fold(l.number)]
		// A closed department does not block one that took over its code.
		if active := slices.DeleteFunc(slices.Clone(same), func(e *entry) bool { return e.disabled }); len(active) > 0 {
			same = active
		} else if len(found) == 0 {
			continue
		}
		if !slices.Contains(same, l) {
			continue
		}
		if len(same) > 1 || len(found) > 1 {
			note := fmt.Sprintf("%s重复：北森 %d 个、金蝶 %d 个", words.number, len(same), len(found))
			for _, e := range same {
				if !e.done {
					emit(conflict, e, nil, note)
				}
			}
			for _, e := range found {
				if !e.done {
					emit(conflict, nil, e, note)
				}
			}
			continue
		}
		if len(found) == 0 {
			continue
		}
		r := found[0]
		var problems []string
		if r.done || r.sourceID != "" {
			problems = append(problems, "金蝶这条资料已写了另一个北森 ID")
		}
		if l.number != r.number {
			problems = append(problems, words.number+"只有大小写不同")
		}
		if normalize(l.name) != normalize(r.name) {
			problems = append(problems, words.name+"不同")
		}
		if byPath && l.parentKey() != r.parentKey() {
			problems = append(problems, "上级不同")
		}
		if len(problems) > 0 {
			emit(conflict, l, r, problems...)
		} else {
			emit(suggested, l, r)
		}
	}

	if byPath {
		leftByPath, rightByPath := groupByPath(left), groupByPath(right)
		for _, l := range left {
			same, found := leftByPath[l.fullKey()], rightByPath[l.fullKey()]
			if l.done || l.disabled || len(same) != 1 || len(found) != 1 {
				continue
			}
			if r := found[0]; !r.done && r.sourceID == "" {
				emit(suggested, l, r, words.number+"不同，上级和名称相同，请核对机构和组织")
			}
		}
	}

	for _, l := range left {
		switch {
		case l.done || l.disabled:
		case l.number == "":
			emit(onlyBeisen, l, nil, "北森缺"+words.number)
		default:
			emit(onlyBeisen, l, nil)
		}
	}
	for _, r := range right {
		switch {
		case r.done:
		case len(rightByNumber[fold(r.number)]) > 1:
			emit(onlyKingdee, nil, r, "金蝶"+words.number+"重复")
		default:
			emit(onlyKingdee, nil, r)
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Compare(slices.Index(results, a.Result), slices.Index(results, b.Result))
	})
	return rows
}

func groupByNumber(entries []*entry) map[string][]*entry {
	groups := map[string][]*entry{}
	for _, e := range entries {
		if key := fold(e.number); key != "" {
			groups[key] = append(groups[key], e)
		}
	}
	return groups
}

// groupByPath ignores disabled entries.
func groupByPath(entries []*entry) map[string][]*entry {
	groups := map[string][]*entry{}
	for _, e := range entries {
		if !e.disabled {
			groups[e.fullKey()] = append(groups[e.fullKey()], e)
		}
	}
	return groups
}

const (
	departmentReport   = "departments.csv"
	employeeReport     = "employees.csv"
	organizationReport = "organizations.csv"
	positionReport     = "positions.csv"
	assignmentReport   = "assignments.csv"
)

const (
	sourceIDColumn = "北森 ID"
	targetIDColumn = "金蝶内码"
	confirmColumn  = "确认" // filled in by people, read by --stamp
)

// headers are the columns of the reports that --stamp reads.
var headers = map[string][]string{
	departmentReport: {"结果", sourceIDColumn, "北森编码", "北森名称", "北森上级", "北森机构", targetIDColumn, "金蝶编码", "金蝶名称", "金蝶上级", "金蝶组织", "备注", confirmColumn},
	employeeReport:   {"结果", sourceIDColumn, "北森工号", "北森姓名", targetIDColumn, "金蝶工号", "金蝶姓名", "备注", confirmColumn},
	positionReport:   {"结果", sourceIDColumn, "北森职位", "北森部门", targetIDColumn, "金蝶编码", "金蝶名称", "金蝶部门", "金蝶组织", "备注", confirmColumn},
	assignmentReport: {"结果", sourceIDColumn, "北森工号", "北森姓名", "北森部门", "北森职位", targetIDColumn, "金蝶编码", "金蝶名称", "金蝶员工", "金蝶部门", "金蝶岗位", "备注", confirmColumn},
}

// compare reads both systems and writes the reports into dir.
func compare(ctx context.Context, out io.Writer, source hrSource, target hr.Querier, fields hr.FieldMap, dir string, now time.Time) error {
	if err := checkReportDir(dir, departmentReport, employeeReport, organizationReport, positionReport, assignmentReport); err != nil {
		return publicError{err}
	}
	failed := func(what string, err error) error {
		fmt.Fprintf(out, "[失败] 读取%s：%s：%v\n", what, classText(err), err)
		return errStepFailed
	}
	organizations, err := source.Organizations(ctx, now)
	if err != nil {
		return failed("北森组织", err)
	}
	companies := companyRows(organizations, fields.CompanyTypes)
	if len(companies) == 0 {
		return publicError{errors.New("北森组织里没有 companyTypes 指定的机构，请按 --probe 显示的组织大类修改字段文件")}
	}
	employees, err := source.Employees(ctx, now, false)
	if err != nil {
		return failed("北森员工", err)
	}
	kingdeeDepartments, err := hr.Load(ctx, target, fields.Department, "")
	if err != nil {
		return failed("金蝶部门", err)
	}
	kingdeeEmployees, err := hr.Load(ctx, target, fields.Employee, "")
	if err != nil {
		return failed("金蝶员工", err)
	}

	departmentRows := compareDepartments(organizations, kingdeeDepartments, fields.CompanyTypes)
	employeeRows := compareEmployees(employees, kingdeeEmployees)
	for _, report := range []struct {
		name   string
		header []string
		rows   [][]string
	}{
		{departmentReport, headers[departmentReport], departmentLines(departmentRows)},
		{employeeReport, headers[employeeReport], employeeLines(employeeRows)},
		{organizationReport, []string{"北森 ID", "机构编码", "机构名称", "上级机构", "状态"}, companies},
	} {
		if err := writeReport(dir, report.name, report.header, report.rows); err != nil {
			return publicError{fmt.Errorf("写不了 %s，请检查目录权限和磁盘空间", report.name)}
		}
	}
	fmt.Fprintf(out, "部门：%s\n员工：%s\n机构：%d 个\n", summary(departmentLines(departmentRows)), summary(employeeLines(employeeRows)), len(companies))
	virtual, closed := leftOut(organizations, departmentRows, fields.CompanyTypes)
	fmt.Fprintf(out, "未列入：虚拟部门 %d 个、北森已停用且金蝶没有的部门 %d 个\n", virtual, closed)
	stepErr := compareWorkplaces(ctx, out, source, target, fields, dir, organizations, employees, kingdeeDepartments, kingdeeEmployees)
	fmt.Fprintf(out, "结果已写入 %s\n文件含姓名和工号：不要放进代码仓库，不要外发，用完删除。\n", dir)
	return stepErr
}

// leftOut counts the departments compareDepartments did not report.
func leftOut(organizations []beisen.Organization, rows []row, companyTypes []string) (virtual, closed int) {
	reported := map[string]bool{}
	for _, r := range rows {
		reported[r.SourceID] = true
	}
	for _, o := range organizations {
		switch {
		case slices.Contains(companyTypes, o.BroadType):
		case o.Virtual:
			virtual++
		case !reported[strconv.FormatInt(o.OID, 10)]:
			closed++
		}
	}
	return virtual, closed
}

func summary(lines [][]string) string {
	counts := map[string]int{}
	for _, line := range lines {
		counts[line[0]]++
	}
	var parts []string
	for _, result := range results {
		parts = append(parts, fmt.Sprintf("%s %d", result, counts[result]))
	}
	return strings.Join(parts, "、")
}

func departmentLines(rows []row) (lines [][]string) {
	for _, r := range rows {
		lines = append(lines, []string{r.Result, r.SourceID, r.SourceCode, r.SourceName, r.SourceParent, r.SourceCompany, r.KingdeeID, r.KingdeeNumber, r.KingdeeName, r.KingdeeParent, r.KingdeeOrg, r.Note, ""})
	}
	return lines
}

func employeeLines(rows []row) (lines [][]string) {
	for _, r := range rows {
		lines = append(lines, []string{r.Result, r.SourceID, r.SourceCode, r.SourceName, r.KingdeeID, r.KingdeeNumber, r.KingdeeName, r.Note, ""})
	}
	return lines
}

// companyRows lists the companies, which IT maps to Kingdee organizations.
func companyRows(organizations []beisen.Organization, companyTypes []string) (lines [][]string) {
	names := map[int64]string{}
	for _, o := range organizations {
		names[o.OID] = o.Name
	}
	for _, o := range organizations {
		if !slices.Contains(companyTypes, o.BroadType) {
			continue
		}
		status := "启用"
		if !o.Active {
			status = "停用"
		}
		lines = append(lines, []string{strconv.FormatInt(o.OID, 10), o.Code, o.Name, names[o.ParentOID], status})
	}
	return lines
}
