// Package hr syncs departments from Beisen to Kingdee.
package hr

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

// FieldMap names the Kingdee forms and fields to read.
type FieldMap struct {
	CompanyTypes []string   `json:"companyTypes"` // Beisen organization types that are companies
	Department   FormFields `json:"department"`
	Employee     FormFields `json:"employee"`
}

// FormFields leaves a field empty when the form does not have it.
type FormFields struct {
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

// columns lists the fields in the order Load reads them.
func (f FormFields) columns() []string {
	return []string{f.KeyField, f.NumberField, f.StaffNumberField, f.NameField, f.ParentField, f.OrgField, f.StatusField, f.SourceField}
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
	d, e := fields.Department, fields.Employee
	if err := d.validate([]string{d.KeyField, d.NumberField, d.NameField, d.ParentField, d.OrgField, d.StatusField}, []string{d.StaffNumberField}); err != nil {
		return fields, fmt.Errorf("department：%w", err)
	}
	if err := e.validate([]string{e.KeyField, e.NumberField, e.NameField, e.StatusField}, []string{e.ParentField, e.OrgField}); err != nil {
		return fields, fmt.Errorf("employee：%w", err)
	}
	return fields, nil
}

// Querier is the read-only part of the Kingdee client.
type Querier interface {
	Query(ctx context.Context, q kingdee.BillQuery) ([][]any, error)
}

// Item is one row of a form.
type Item struct {
	ID, Number, StaffNumber, Name string
	ParentNumber, Org, SourceID   string
	Disabled                      bool
}

const forbidden = "B"

// Load reads the rows matching filter, all of them when it is empty.
func Load(ctx context.Context, client Querier, f FormFields, filter string) ([]Item, error) {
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
		items = append(items, Item{ID: cell(0), Number: cell(1), StaffNumber: cell(2), Name: cell(3), ParentNumber: cell(4), Org: cell(5), Disabled: cell(6) == forbidden, SourceID: cell(7)})
	}
	return items, nil
}
