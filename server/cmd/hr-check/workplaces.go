package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
)

// Positions and assignments have no number or name that both systems share.
// They are compared by the Beisen IDs of what they belong to, so departments
// have to get their IDs first, then positions and employees, then assignments.

// node is one side of such a comparison.
type node struct {
	id       string
	key      string   // equal on both sides for the same thing, empty when not known
	cells    []string // as in the report
	sourceID string   // Kingdee only: the Beisen ID it already has
	disabled bool     // Kingdee only
	note     string   // shown when nothing matches
	done     bool
}

// pair returns report lines without the confirmation. repeated explains several
// Kingdee documents with one key.
func pair(left, right []*node, leftCells, rightCells int, repeated string) [][]string {
	var lines [][]string
	emit := func(result string, l, r *node, note string) {
		line := []string{result}
		if l != nil {
			l.done = true
			line = append(append(line, l.id), l.cells...)
		} else {
			line = append(line, make([]string, 1+leftCells)...)
		}
		if r != nil {
			r.done = true
			line = append(append(line, r.id), r.cells...)
		} else {
			line = append(line, make([]string, 1+rightCells)...)
		}
		lines = append(lines, append(line, note, ""))
	}
	bySource, byKey, leftByKey := map[string][]*node{}, map[string][]*node{}, map[string]int{}
	for _, l := range left {
		leftByKey[l.key]++
	}
	for _, r := range right {
		if r.sourceID != "" {
			bySource[r.sourceID] = append(bySource[r.sourceID], r)
		}
		if r.key != "" && !r.disabled {
			byKey[r.key] = append(byKey[r.key], r)
		}
	}
	for _, l := range left {
		found := bySource[l.id]
		if len(found) == 1 {
			emit(matched, l, found[0], "")
			continue
		}
		for _, r := range found {
			emit(conflict, l, r, "金蝶有多条资料写了同一个北森 ID")
		}
	}
	for _, l := range left {
		if l.done || l.key == "" {
			continue
		}
		found := byKey[l.key]
		switch {
		case len(found) == 0:
		case len(found) > 1 || leftByKey[l.key] > 1:
			for _, r := range found {
				emit(conflict, l, r, repeated)
			}
		case found[0].sourceID != "":
			emit(conflict, l, found[0], "金蝶这条资料已写了另一个北森 ID")
		default:
			emit(suggested, l, found[0], "")
		}
	}
	for _, l := range left {
		if !l.done {
			emit(onlyBeisen, l, nil, l.note)
		}
	}
	for _, r := range right {
		if !r.done {
			note := r.note
			if r.disabled {
				note = "金蝶已禁用"
			}
			emit(onlyKingdee, nil, r, note)
		}
	}
	slices.SortStableFunc(lines, func(a, b []string) int {
		return cmp.Compare(slices.Index(results, a[0]), slices.Index(results, b[0]))
	})
	return lines
}

// finder looks a document up by number, first in the given organization. In
// another one the number must mean a single Beisen ID.
func finder(items []hr.Item) func(org, number string) hr.Item {
	byNumber := map[string][]hr.Item{}
	for _, item := range items {
		byNumber[fold(item.Number)] = append(byNumber[fold(item.Number)], item)
	}
	return func(org, number string) hr.Item {
		if fold(number) == "" {
			return hr.Item{}
		}
		found := byNumber[fold(number)]
		if i := slices.IndexFunc(found, func(item hr.Item) bool { return item.Org == org }); i >= 0 {
			return found[i]
		}
		if len(found) == 0 || slices.ContainsFunc(found, func(item hr.Item) bool { return item.SourceID != found[0].SourceID }) {
			return hr.Item{}
		}
		return found[0]
	}
}

func hasSourceID(items []hr.Item) bool {
	return slices.ContainsFunc(items, func(item hr.Item) bool { return item.SourceID != "" })
}

// comparePositions compares by department and name.
func comparePositions(source []hr.Position, departmentNames map[int64]string, target, departments []hr.Item) [][]string {
	stamped := map[string]bool{}
	for _, d := range departments {
		stamped[d.SourceID] = true
	}
	keyOf := func(department, name string) string { return pathKey([]string{department, name}) }
	var left, right []*node
	for _, p := range source {
		department := strconv.FormatInt(p.DepartmentOID, 10)
		l := &node{id: p.Key(), cells: []string{p.Name, departmentNames[p.DepartmentOID]}}
		switch {
		case p.Name == "":
			l.note = "北森查不到这个职位，或它没有名称"
		case !stamped[department]:
			l.note = "部门在金蝶还没有北森 ID，请先写入部门再对照"
		default:
			l.key = keyOf(department, p.Name)
		}
		left = append(left, l)
	}
	departmentOf := finder(departments)
	for _, item := range target {
		department := departmentOf(item.Org, item.DepartmentNumber)
		r := &node{id: item.ID, sourceID: item.SourceID, disabled: item.Disabled, cells: []string{item.Number, item.Name, cmp.Or(department.Name, item.DepartmentNumber), item.Org}}
		if department.SourceID == "" {
			r.note = "部门还没有北森 ID，或在几个组织里不同"
		} else {
			r.key = keyOf(department.SourceID, item.Name)
		}
		right = append(right, r)
	}
	return pair(left, right, 2, 4, "同一部门有多个同名岗位，请只保留或确认其中一个")
}

// compareAssignments compares by employee, department and position. It leaves
// out disabled assignments without a Beisen ID, which are history.
func compareAssignments(source []hr.Employee, departmentNames map[int64]string, positionNames map[string]string, target, employees, departments, positions []hr.Item) [][]string {
	stamped := map[string]bool{}
	for _, item := range slices.Concat(employees, positions) { // the two kinds of ID differ
		stamped[item.SourceID] = true
	}
	var left, right []*node
	for _, e := range source {
		if e.DepartmentOID == 0 || e.PositionOID == "" {
			continue // the flow reports them
		}
		l := &node{id: e.AssignmentKey(), cells: []string{e.Number, e.Name, departmentNames[e.DepartmentOID], positionNames[e.PositionOID]}}
		if stamped[e.Key()] && stamped[e.Position().Key()] {
			l.key = l.id
		} else {
			l.note = "员工或岗位在金蝶还没有北森 ID，请先写入再对照"
		}
		left = append(left, l)
	}
	employeeOf, departmentOf, positionOf := finder(employees), finder(departments), finder(positions)
	for _, item := range target {
		if item.Disabled && item.SourceID == "" {
			continue
		}
		employee, department, position := employeeOf(item.Org, item.EmployeeNumber), departmentOf(item.Org, item.DepartmentNumber), positionOf(item.Org, item.PositionNumber)
		r := &node{id: item.ID, sourceID: item.SourceID, disabled: item.Disabled, cells: []string{
			item.Number, item.Name, item.EmployeeNumber, cmp.Or(department.Name, item.DepartmentNumber), cmp.Or(position.Name, item.PositionNumber),
		}}
		if employee.SourceID == "" || position.SourceID == "" {
			r.note = "员工或岗位还没有北森 ID"
		} else {
			r.key = employee.SourceID + ":" + position.SourceID // which names the department too
		}
		right = append(right, r)
	}
	return pair(left, right, 4, 5, "同一个人有多条相同的任岗，请只保留或确认其中一条")
}

// compareWorkplaces adds the reports about positions and assignments as far as
// the Beisen IDs they build on are there.
func compareWorkplaces(ctx context.Context, out io.Writer, source hrSource, target hr.Querier, fields hr.FieldMap, dir string, organizations []beisen.Organization, people []beisen.Employee, departments, employees []hr.Item) error {
	if !hasSourceID(departments) {
		fmt.Fprintln(out, "岗位、任岗：还不能对照。先把部门的北森 ID 写入金蝶，再运行一次")
		return nil
	}
	failed := func(what string, err error) error {
		fmt.Fprintf(out, "[失败] 读取%s：%s：%v\n", what, classText(err), err)
		return errStepFailed
	}
	write := func(name string, lines [][]string) error {
		if err := writeReport(dir, name, headers[name], lines); err != nil {
			return publicError{errors.New("写不了 " + name + "，请检查目录权限和磁盘空间")}
		}
		return nil
	}

	departmentNames := map[int64]string{}
	for _, o := range organizations {
		departmentNames[o.OID] = o.Name
	}
	used := hr.UsedPositions(organizations, people, fields.CompanyTypes)
	var oids []string
	for _, p := range used {
		oids = append(oids, p.PositionOID)
	}
	details, err := source.Positions(ctx, oids)
	if err != nil {
		return failed("北森职位", err)
	}
	positionNames := map[string]string{}
	for _, detail := range details {
		positionNames[detail.OID] = detail.Name
	}
	for i := range used {
		used[i].Name = positionNames[used[i].PositionOID]
	}
	positions, err := hr.Load(ctx, target, fields.Position, "")
	if err != nil {
		return failed("金蝶岗位", err)
	}
	lines := comparePositions(used, departmentNames, positions, departments)
	if err := write(positionReport, lines); err != nil {
		return err
	}
	fmt.Fprintf(out, "岗位：%s\n", summary(lines))

	if !hasSourceID(positions) || !hasSourceID(employees) {
		fmt.Fprintln(out, "任岗：还不能对照。先把岗位和员工的北森 ID 写入金蝶，再运行一次")
		return nil
	}
	assignments, err := hr.Load(ctx, target, fields.Assignment, "")
	if err != nil {
		return failed("金蝶任岗", err)
	}
	lines = compareAssignments(hr.AtWork(organizations, people, fields.CompanyTypes), departmentNames, positionNames, assignments, employees, departments, positions)
	if err := write(assignmentReport, lines); err != nil {
		return err
	}
	fmt.Fprintf(out, "任岗：%s\n", summary(lines))
	return nil
}
