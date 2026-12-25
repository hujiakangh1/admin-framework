package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// The default identifiers come from public documents and have not been checked
// against a real Kingdee account.
//
//go:embed kingdee-fields.json
var defaultFieldFile []byte

// fieldMap names the Kingdee forms and fields to read.
type fieldMap struct {
	CompanyTypes []string   `json:"companyTypes"` // Beisen organization types that are companies
	Department   formFields `json:"department"`
	Employee     formFields `json:"employee"`
}

// formFields leaves a field empty when the form does not have it.
type formFields struct {
	Form             string `json:"form"`
	KeyField         string `json:"keyField"`
	NumberField      string `json:"numberField"`
	StaffNumberField string `json:"staffNumberField"`
	NameField        string `json:"nameField"`
	ParentField      string `json:"parentField"`
	OrgField         string `json:"orgField"`
	StatusField      string `json:"statusField"`
	SourceField      string `json:"sourceField"` // the Beisen ID, empty before it is added
}

// columns lists the fields in the order loadItems reads them.
func (f formFields) columns() []string {
	return []string{f.KeyField, f.NumberField, f.StaffNumberField, f.NameField, f.ParentField, f.OrgField, f.StatusField, f.SourceField}
}

var formPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

func (f formFields) validate(required, unsupported []string) error {
	if !formPattern.MatchString(f.Form) {
		return errors.New("form 不正确")
	}
	if slices.Contains(required, "") {
		return errors.New("缺少必填的字段")
	}
	if slices.ContainsFunc(unsupported, func(field string) bool { return field != "" }) {
		return errors.New("填写了这种资料没有的字段")
	}
	for _, field := range f.columns() {
		if field == "" {
			continue
		}
		for part := range strings.SplitSeq(field, ".") {
			if !transport.ValidFieldKey(part) {
				return errors.New("字段标识须以 F 开头，只含字母、数字、下划线，关联字段用点号连接")
			}
		}
	}
	return nil
}

// readFields reads a field file, or the built-in one when path is empty.
func readFields(path string) (fieldMap, error) {
	var fields fieldMap
	content := defaultFieldFile
	if path != "" {
		var err error
		if content, err = os.ReadFile(path); err != nil {
			return fields, errors.New("文件打不开")
		}
	}
	content = bytes.TrimPrefix(content, []byte("\uFEFF")) // Notepad may add a byte order mark
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return fields, fmt.Errorf("JSON 不正确：%w", err)
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fields, errors.New("JSON 不正确：只能有一个对象")
	}
	if len(fields.CompanyTypes) == 0 || slices.Contains(fields.CompanyTypes, "") {
		return fields, errors.New("companyTypes 必须填写")
	}
	d, e := fields.Department, fields.Employee
	if err := d.validate([]string{d.KeyField, d.NumberField, d.NameField, d.ParentField, d.OrgField, d.StatusField}, []string{d.StaffNumberField}); err != nil {
		return fields, fmt.Errorf("department：%w", err)
	}
	if err := e.validate([]string{e.KeyField, e.NumberField, e.NameField, e.StatusField}, []string{e.ParentField, e.OrgField}); err != nil {
		return fields, fmt.Errorf("employee：%w", err)
	}
	return fields, nil
}

// kingdeeSource is the part of the Kingdee client this tool uses.
type kingdeeSource interface {
	Query(ctx context.Context, q kingdee.BillQuery) ([][]any, error)
}

// kingdeeItem is one department or employee row.
type kingdeeItem struct {
	ID, Number, StaffNumber, Name string
	ParentNumber, Org, SourceID   string
	Disabled                      bool
}

const forbidden = "B"

func loadItems(ctx context.Context, client kingdeeSource, f formFields) ([]kingdeeItem, error) {
	var keys []string
	index := make([]int, 0, 8) // of each column in a row, -1 when not queried
	for _, field := range f.columns() {
		if field == "" {
			index = append(index, -1)
			continue
		}
		index = append(index, len(keys))
		keys = append(keys, field)
	}
	rows, err := client.Query(ctx, kingdee.BillQuery{FormID: f.Form, FieldKeys: strings.Join(keys, ","), OrderString: f.KeyField + " ASC"})
	if err != nil {
		return nil, err
	}
	var items []kingdeeItem
	for _, cells := range rows {
		cell := func(column int) string {
			if index[column] < 0 {
				return ""
			}
			return kingdee.CellString(cells, index[column])
		}
		items = append(items, kingdeeItem{ID: cell(0), Number: cell(1), StaffNumber: cell(2), Name: cell(3), ParentNumber: cell(4), Org: cell(5), Disabled: cell(6) == forbidden, SourceID: cell(7)})
	}
	return items, nil
}

// departmentEntries turns Kingdee rows into entries. The same department can
// have one row in each organization using it, and other departments can have
// the same number in other organizations: rows become one entry only when
// number, name, parents and Beisen ID agree.
func departmentEntries(items []kingdeeItem) []*entry {
	type place struct{ org, number string }
	byPlace := map[place]kingdeeItem{}
	byNumber := map[string][]kingdeeItem{}
	for _, item := range items {
		number := fold(item.Number)
		byPlace[place{item.Org, number}] = item
		byNumber[number] = append(byNumber[number], item)
	}
	// parentOf prefers the item's own organization. Elsewhere the number must
	// mean one department.
	parentOf := func(item kingdeeItem) (kingdeeItem, bool) {
		number := fold(item.ParentNumber)
		if parent, ok := byPlace[place{item.Org, number}]; ok {
			return parent, true
		}
		found := byNumber[number]
		if len(found) == 0 || slices.ContainsFunc(found, func(other kingdeeItem) bool { return normalize(other.Name) != normalize(found[0].Name) }) {
			return kingdeeItem{}, false
		}
		return found[0], true
	}

	type group struct {
		first   kingdeeItem
		parents []string
		rows    []kingdeeItem
	}
	var groups []*group
	byKey := map[string][]*group{}
	for _, item := range items {
		var parents []string
		seen := map[place]bool{{item.Org, fold(item.Number)}: true}
		for at := item; at.ParentNumber != ""; {
			parent, ok := parentOf(at)
			if !ok {
				parents = append(parents, unknownParent(at.ParentNumber))
				break
			}
			if key := (place{parent.Org, fold(parent.Number)}); seen[key] {
				break
			} else {
				seen[key] = true
			}
			parents = append(parents, parent.Name)
			at = parent
		}
		slices.Reverse(parents)

		key := pathKey(append(slices.Clone(parents), item.Name, item.Number))
		i := slices.IndexFunc(byKey[key], func(g *group) bool {
			return g.first.SourceID == item.SourceID &&
				!slices.ContainsFunc(g.rows, func(row kingdeeItem) bool { return row.Org == item.Org })
		})
		if i >= 0 {
			byKey[key][i].rows = append(byKey[key][i].rows, item)
			continue
		}
		g := &group{first: item, parents: parents, rows: []kingdeeItem{item}}
		groups = append(groups, g)
		byKey[key] = append(byKey[key], g)
	}

	var entries []*entry
	for _, g := range groups {
		e := &entry{number: g.first.Number, name: g.first.Name, parents: g.parents, sourceID: g.first.SourceID}
		var closed []kingdeeItem
		shown := slices.DeleteFunc(slices.Clone(g.rows), func(row kingdeeItem) bool {
			if row.Disabled {
				closed = append(closed, row)
			}
			return row.Disabled
		})
		if len(shown) == 0 {
			shown, closed, e.disabled = closed, nil, true
		}
		var ids, orgs, notes []string
		for _, row := range shown {
			ids, orgs = append(ids, row.ID), append(orgs, row.Org)
		}
		e.id, e.organization = strings.Join(ids, "、"), strings.Join(orgs, "、")
		if len(shown) > 1 && e.sourceID == "" {
			notes = append(notes, fmt.Sprintf("金蝶 %d 个组织各有一条，请确认是同一个部门", len(shown)))
		}
		for _, row := range closed {
			notes = append(notes, fmt.Sprintf("另有已禁用的 %s（组织 %s）", row.ID, row.Org))
		}
		e.note = strings.Join(notes, "；")
		entries = append(entries, e)
	}
	return entries
}
