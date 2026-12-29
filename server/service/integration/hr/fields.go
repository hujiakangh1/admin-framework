// Package hr syncs departments, positions and employees from Beisen to Kingdee.
package hr

import (
	"bytes"
	"cmp"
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

// FieldMap names the Kingdee forms and fields to read.
type FieldMap struct {
	CompanyTypes []string `json:"companyTypes"` // Beisen organization types that are companies
	// LeftStatuses are the Beisen employee statuses of people who have left.
	// While it is empty, nobody is treated as having left.
	LeftStatuses []string   `json:"leftStatuses"`
	Department   FormFields `json:"department"`
	Employee     FormFields `json:"employee"`
	Assignment   FormFields `json:"assignment"` // who works in which department
	Position     FormFields `json:"position"`   // a position belongs to one department
	User         FormFields `json:"user"`       // who can log in
}

// FormFields leaves a field empty when the form does not have it.
type FormFields struct {
	Form                string `json:"form"`
	KeyField            string `json:"keyField"`
	NumberField         string `json:"numberField"`
	StaffNumberField    string `json:"staffNumberField"`
	NameField           string `json:"nameField"`
	ParentField         string `json:"parentField"`
	OrgField            string `json:"orgField"`
	StatusField         string `json:"statusField"`
	DocumentStatusField string `json:"documentStatusField"`
	DepartmentField     string `json:"departmentField"`
	PositionField       string `json:"positionField"`
	SourceField         string `json:"sourceField"` // the Beisen ID; empty for the one of the connection

	// EmployeeField leads to the employee. It is written and searched for, not
	// read.
	EmployeeField string `json:"employeeField"`

	// These are only written.
	CreateOrgField string         `json:"createOrgField"`
	UseOrgField    string         `json:"useOrgField"` // when OrgField is not read
	StartDateField string         `json:"startDateField"`
	CreateDefaults map[string]any `json:"createDefaults"` // more values of a new document
}

// WithSource fills in the connection's Beisen ID field.
func (f FormFields) WithSource(field string) FormFields {
	f.SourceField = cmp.Or(f.SourceField, field)
	return f
}

// columns lists the fields in the order Load reads them.
func (f FormFields) columns() []string {
	return []string{
		f.KeyField, f.NumberField, f.StaffNumberField, f.NameField, f.ParentField, f.OrgField, f.StatusField,
		f.DocumentStatusField, f.DepartmentField, f.PositionField, f.SourceField,
	}
}

var formPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

func (f FormFields) validate(required, unsupported []string) error {
	if !formPattern.MatchString(f.Form) {
		return errors.New("form 不正确")
	}
	if slices.Contains(required, "") {
		return errors.New("缺少必填的字段")
	}
	if slices.ContainsFunc(unsupported, func(field string) bool { return field != "" }) {
		return errors.New("填写了这种资料没有的字段")
	}
	for _, field := range append(f.columns(), f.EmployeeField, f.CreateOrgField, f.UseOrgField, f.StartDateField) {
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

// DefaultFields returns the built-in field file.
func DefaultFields() FieldMap {
	fields, err := ReadFields("")
	if err != nil {
		panic(err) // the built-in file is tested
	}
	return fields
}

// ReadFields reads a field file, or the built-in one when path is empty.
func ReadFields(path string) (FieldMap, error) {
	var fields FieldMap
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
	if slices.Contains(fields.LeftStatuses, "") {
		return fields, errors.New("leftStatuses 不能有空值")
	}
	if fields.Assignment.Form == "" && path != "" { // files written for the first hr-check
		fields.Assignment = DefaultFields().Assignment
	}
	if fields.Position.Form == "" && path != "" {
		fields.Position = DefaultFields().Position
	}
	if fields.User.Form == "" && path != "" {
		fields.User = DefaultFields().User
	}
	d, e, a, p := fields.Department, fields.Employee, fields.Assignment, fields.Position
	if err := d.validate([]string{d.KeyField, d.NumberField, d.NameField, d.ParentField, d.OrgField, d.StatusField}, []string{d.StaffNumberField, d.DepartmentField, d.PositionField}); err != nil {
		return fields, fmt.Errorf("department：%w", err)
	}
	if err := e.validate([]string{e.KeyField, e.NumberField, e.NameField, e.StatusField}, []string{e.ParentField, e.OrgField, e.DepartmentField, e.PositionField}); err != nil {
		return fields, fmt.Errorf("employee：%w", err)
	}
	if err := a.validate([]string{a.KeyField, a.NumberField, a.OrgField, a.StatusField, a.DepartmentField, a.PositionField}, []string{a.StaffNumberField, a.ParentField}); err != nil {
		return fields, fmt.Errorf("assignment：%w", err)
	}
	if err := p.validate([]string{p.KeyField, p.NumberField, p.NameField, p.OrgField, p.StatusField, p.DepartmentField}, []string{p.StaffNumberField, p.ParentField, p.PositionField}); err != nil {
		return fields, fmt.Errorf("position：%w", err)
	}
	u := fields.User
	if err := u.validate([]string{u.KeyField, u.NumberField, u.NameField, u.StatusField, u.EmployeeField}, []string{u.StaffNumberField, u.ParentField, u.OrgField, u.DepartmentField, u.PositionField, u.SourceField}); err != nil {
		return fields, fmt.Errorf("user：%w", err)
	}
	return fields, nil
}

// Querier is the read-only part of the Kingdee client.
type Querier interface {
	Query(ctx context.Context, q kingdee.BillQuery) ([][]any, error)
}

// Item is one row of a form.
type Item struct {
	ID, Number, StaffNumber, Name                  string
	ParentNumber, DepartmentNumber, PositionNumber string
	Org, SourceID                                  string
	Audited, Disabled                              bool
}

// Values of the two status fields.
const (
	audited   = "C"
	forbidden = "B"
)

// Load reads the rows matching filter, all of them when it is empty.
func Load(ctx context.Context, client Querier, f FormFields, filter string) ([]Item, error) {
	var keys []string
	var index []int // of each column in a row, -1 when not queried
	for _, field := range f.columns() {
		if field == "" {
			index = append(index, -1)
			continue
		}
		index = append(index, len(keys))
		keys = append(keys, field)
	}
	rows, err := client.Query(ctx, kingdee.BillQuery{FormID: f.Form, FieldKeys: strings.Join(keys, ","), FilterString: filter, OrderString: f.KeyField + " ASC"})
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, cells := range rows {
		cell := func(column int) string {
			if index[column] < 0 {
				return ""
			}
			return kingdee.CellString(cells, index[column])
		}
		items = append(items, Item{
			ID: cell(0), Number: cell(1), StaffNumber: cell(2), Name: cell(3), ParentNumber: cell(4), Org: cell(5),
			Disabled: cell(6) == forbidden, Audited: cell(7) == audited,
			DepartmentNumber: cell(8), PositionNumber: cell(9), SourceID: cell(10),
		})
	}
	return items, nil
}
