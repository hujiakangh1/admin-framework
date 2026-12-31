package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// Fields names the Kingdee forms and fields to read. They differ between
// accounts and have not been confirmed, so nothing is built in: a person fills
// in a copy of kingdee-fields.example.json.
type Fields struct {
	Materials    Form `json:"materials"`
	BOM          Form `json:"bom"`
	Orders       Form `json:"orders"`
	Requirements Form `json:"requirements"`
	Stocks       Form `json:"stocks"`
	Purchases    Form `json:"purchases"`
	Plans        Form `json:"plans"`
	Changes      Form `json:"changes"`
	Receipts     Form `json:"receipts"`
}

// Form describes one kind of data.
type Form struct {
	Form   string                       `json:"form"`
	Key    string                       `json:"key"`    // the ID that is unique for every row
	Filter string                       `json:"filter"` // an extra condition, such as audited documents only
	Fields map[string]string            `json:"fields"` // Kingdee field by our name
	Values map[string]map[string]string `json:"values"` // our value by Kingdee value, by our field name
}

// section lists what a Form has to hold.
type section struct {
	name, title        string
	required, optional []string
	values             map[string][]string
	form               func(*Fields) *Form
}

var (
	materialKinds = []string{string(shortage.Purchased), string(shortage.Made)}

	materials = &section{
		name: "materials", title: "物料", required: []string{"code", "name", "unit", "kind", "leadDays"}, optional: []string{"spec"},
		values: map[string][]string{"kind": materialKinds}, form: func(f *Fields) *Form { return &f.Materials },
	}
	bom = &section{
		name: "bom", title: "BOM", required: []string{"number", "product", "material", "usage", "effective"}, optional: []string{"change"},
		form: func(f *Fields) *Form { return &f.BOM },
	}
	orders = &section{
		name: "orders", title: "生产订单", required: []string{"number", "product", "qty", "status", "start"}, optional: []string{"finish"},
		values: map[string][]string{"status": {
			string(shortage.Planned), string(shortage.Released), string(shortage.Started),
			string(shortage.Finished), string(shortage.Closed), string(shortage.Canceled),
		}},
		form: func(f *Fields) *Form { return &f.Orders },
	}
	requirements = &section{
		name: "requirements", title: "生产用料清单", required: []string{"number", "line", "order", "material", "required", "issued", "needDate"},
		form: func(f *Fields) *Form { return &f.Requirements },
	}
	stocks = &section{
		name: "stocks", title: "即时库存", required: []string{"material", "warehouse", "qty", "status"}, optional: []string{"lot", "source"},
		values: map[string][]string{"status": {string(shortage.Usable), string(shortage.Inspecting), string(shortage.Frozen)}},
		form:   func(f *Fields) *Form { return &f.Stocks },
	}
	purchases = &section{
		name: "purchases", title: "采购订单", required: []string{"number", "line", "material", "qty", "open", "ordered", "expected", "status"}, optional: []string{"supplier"},
		values: map[string][]string{"status": {string(shortage.Open), string(shortage.PurchaseClosed)}},
		form:   func(f *Fields) *Form { return &f.Purchases },
	}
	plans = &section{
		name: "plans", title: "计划订单", required: []string{"number", "material", "kind", "qty", "converted", "suggested"},
		values: map[string][]string{"kind": materialKinds}, form: func(f *Fields) *Form { return &f.Plans },
	}
	changes = &section{
		name: "changes", title: "工程变更", required: []string{"number", "product", "material", "action", "effective", "approved"},
		values: map[string][]string{
			"action":   {string(shortage.Added), string(shortage.Removed), string(shortage.Modified)},
			"approved": {"true", "false"},
		},
		form: func(f *Fields) *Form { return &f.Changes },
	}
	receipts = &section{
		name: "receipts", title: "到货记录", required: []string{"number", "purchase", "material", "ordered", "received", "qty"},
		form: func(f *Fields) *Form { return &f.Receipts },
	}

	sections = []*section{materials, bom, orders, requirements, stocks, purchases, plans, changes, receipts}
)

var formPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// ReadFields reads a completed field file. Its error lists everything that is
// still missing.
func ReadFields(path string) (Fields, error) {
	var fields Fields
	content, err := os.ReadFile(path)
	if err != nil {
		return fields, errors.New("金蝶字段文件打不开")
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(content, []byte("\uFEFF")))) // Notepad may add a byte order mark
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return fields, fmt.Errorf("金蝶字段文件的 JSON 不正确：%w", err)
	}
	return fields, fields.validate()
}

func (f *Fields) validate() error {
	var missing []string
	for _, s := range sections {
		form := s.form(f)
		if err := s.checkNames(form); err != nil {
			return err
		}
		if form.Form == "" {
			missing = append(missing, s.name+".form")
		}
		if form.Key == "" {
			missing = append(missing, s.name+".key")
		}
		for _, field := range s.required {
			if form.Fields[field] == "" {
				missing = append(missing, s.name+".fields."+field)
			}
		}
		for _, field := range slices.Sorted(maps.Keys(s.values)) {
			if len(form.Values[field]) == 0 {
				missing = append(missing, s.name+".values."+field)
			}
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("金蝶字段文件还缺少：%s", strings.Join(missing, "、"))
	}
	return nil
}

// checkNames refuses names that are misspelled or unsafe to put in a query.
func (s *section) checkNames(form *Form) error {
	if form.Form != "" && !formPattern.MatchString(form.Form) {
		return fmt.Errorf("金蝶字段文件的 %s.form 不正确", s.name)
	}
	if form.Key != "" && !validField(form.Key) {
		return fmt.Errorf("金蝶字段文件的 %s.key 不正确", s.name)
	}
	for _, name := range slices.Sorted(maps.Keys(form.Fields)) {
		if !slices.Contains(s.required, name) && !slices.Contains(s.optional, name) {
			return fmt.Errorf("金蝶字段文件有不认识的 %s.fields.%s", s.name, name)
		}
		if field := form.Fields[name]; field != "" && !validField(field) {
			return fmt.Errorf("金蝶字段文件的 %s.fields.%s 不正确，字段须以 F 开头，关联字段用点号连接", s.name, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(form.Values)) {
		known, ok := s.values[name]
		if !ok {
			return fmt.Errorf("金蝶字段文件有不认识的 %s.values.%s", s.name, name)
		}
		for _, value := range form.Values[name] {
			if !slices.Contains(known, value) {
				return fmt.Errorf("金蝶字段文件的 %s.values.%s 只能对应 %s", s.name, name, strings.Join(known, "、"))
			}
		}
	}
	return nil
}

func validField(field string) bool {
	for part := range strings.SplitSeq(field, ".") {
		if !transport.ValidFieldKey(part) {
			return false
		}
	}
	return true
}
