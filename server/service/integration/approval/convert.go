package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// Problem codes.
const (
	CodeNotConfigured     = "not_configured"
	CodeFieldChanged      = "field_changed"
	CodeValueMissing      = "value_missing"
	CodeValueInvalid      = "value_invalid"
	CodeCurrency          = "currency"
	CodeTotalMismatch     = "total_mismatch"
	CodeAmountRepeated    = "amount_repeated"
	CodeEmployeeMissing   = "employee_missing"
	CodeDepartmentMissing = "department_missing"
	CodeMappingMissing    = "mapping_missing"
	CodeTargetRepeated    = "target_repeated"
)

// Problem is something that a person has to put right. Its message never holds
// names of people, amounts or bank accounts.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Line is one value of the document as a person reads it.
type Line struct {
	Row   int    `json:"row"` // 0 is the header, entry rows start at 1
	Key   string `json:"key"`
	Title string `json:"title"`
	Value string `json:"value"`
	From  string `json:"from"` // what Feishu calls the base data
}

// Result is a converted approval. Model is only set when there is no problem,
// and holds no external number.
type Result struct {
	Model    map[string]any
	Lines    []Line
	Problems []Problem
}

// BaseData finds Kingdee codes. A problem is for a person to solve; an error
// means that the lookup itself failed.
type BaseData interface {
	Employee(ctx context.Context, openID string) (code string, problem *Problem, err error)
	PostedDepartment(ctx context.Context, employeeCode string) (code string, problem *Problem, err error)
	Department(ctx context.Context, openDepartmentID string) (code, name string, problem *Problem, err error)
	Named(ctx context.Context, kind, name string) (code string, problem *Problem, err error)
}

// Convert turns an approval into the content of a Kingdee document. It reports
// every problem it finds rather than only the first one.
func Convert(ctx context.Context, config Config, instance feishu.Instance, data BaseData) (Result, error) {
	c := &converter{ctx: ctx, config: config, instance: instance, data: data}
	header, entry := c.configuredFields()
	if config.priced() {
		for _, need := range []struct{ widget, title string }{{config.DetailWidget, titleDetail}, {config.TotalWidget, titleTotal}} {
			if need.widget == "" {
				c.report(CodeNotConfigured, "“%s”必填，还没有配置", need.title)
			}
		}
	}
	model, err := c.fill(header, 0)
	if err != nil {
		return Result{}, err
	}
	if c.readRows() {
		entries := make([]map[string]any, c.rowCount())
		for i := range entries {
			if entries[i], err = c.fill(entry, i+1); err != nil {
				return Result{}, err
			}
		}
		model[config.EntryKey] = entries
		c.checkTotal()
		c.checkPrices(entries)
	}
	if len(c.problems) > 0 {
		return Result{Lines: c.lines, Problems: c.problems}, nil
	}
	return Result{Model: model, Lines: c.lines}, nil
}

type converter struct {
	ctx      context.Context
	config   Config
	instance feishu.Instance
	data     BaseData
	rows     [][]feishu.Widget // of the detail table
	lines    []Line
	problems []Problem
}

// report adds a problem once.
func (c *converter) report(code, format string, args ...any) {
	c.add(Problem{Code: code, Message: fmt.Sprintf(format, args...)})
}

func (c *converter) add(problem Problem) {
	if !slices.Contains(c.problems, problem) {
		c.problems = append(c.problems, problem)
	}
}

// configuredFields splits the fields that have a source, and reports required
// ones that do not.
func (c *converter) configuredFields() (header, entry []Field) {
	for _, field := range c.config.Fields {
		field.Value = strings.TrimSpace(field.Value)
		switch {
		case !field.configured():
			if field.needed() {
				c.report(CodeNotConfigured, "“%s”必填，还没有配置", field.Title)
			}
		case field.Entry:
			entry = append(entry, field)
		default:
			header = append(header, field)
		}
	}
	return header, entry
}

// widgetName is how messages call a widget.
func (c *converter) widgetName(id string) string {
	if name := c.config.WidgetNames[id]; name != "" {
		return "“" + name + "”"
	}
	return "“" + id + "”"
}

func findWidget(list []feishu.Widget, id string) (feishu.Widget, bool) {
	i := slices.IndexFunc(list, func(widget feishu.Widget) bool { return widget.ID == id })
	if i < 0 {
		return feishu.Widget{}, false
	}
	return list[i], true
}

// readRows reads the detail table. It reports false when there are no entry
// rows to fill.
func (c *converter) readRows() bool {
	id := c.config.DetailWidget
	if id == "" {
		return true
	}
	table, found := findWidget(c.instance.Widgets, id)
	switch {
	case !found || table.Type != "fieldList":
		c.report(CodeFieldChanged, "飞书表单里没有%s了，请在“审批表单”中重新选择明细表", c.widgetName(id))
	case blank(table.Value):
		c.report(CodeValueMissing, "%s一行都没有", c.widgetName(id))
	case json.Unmarshal(table.Value, &c.rows) != nil:
		c.report(CodeValueInvalid, "读不懂%s的内容，它的结构是 %s", c.widgetName(id), shape(table.Value))
	default:
		return true
	}
	return false
}

// rowCount is 1 without a detail table: the main form is the only row.
func (c *converter) rowCount() int {
	if c.config.DetailWidget == "" {
		return 1
	}
	return len(c.rows)
}

// cell is a widget of the main form or of one detail row.
type cell struct {
	feishu.Widget
	label  string // how messages call it
	empty  bool
	column bool // of the detail table
}

// fits reports whether the widget can fill a field of this kind. A widget with
// content but without a type cannot be checked, so it does not fit.
func (found cell) fits(kind string) bool {
	return found.empty && found.Type == "" || slices.Contains(WidgetTypes[kind], found.Type)
}

// find looks for a widget in this row and then in the main form. A column that
// only some rows have is empty in the others; known is false when the form no
// longer has the widget.
func (c *converter) find(id string, row int) (found cell, known bool) {
	name := c.widgetName(id)
	if row > 0 {
		column := slices.ContainsFunc(c.rows, func(widgets []feishu.Widget) bool {
			_, ok := findWidget(widgets, id)
			return ok
		})
		if column {
			widget, ok := findWidget(c.rows[row-1], id)
			return cell{Widget: widget, label: fmt.Sprintf("第 %d 行%s", row, name), empty: !ok || isEmpty(widget), column: true}, true
		}
	}
	widget, ok := findWidget(c.instance.Widgets, id)
	return cell{Widget: widget, label: name, empty: isEmpty(widget)}, ok
}

// repeats reports whether every detail row reads the same widget of the main
// form.
func (c *converter) repeats(found cell, row int) bool {
	return row > 0 && c.config.DetailWidget != "" && !found.column
}

func isEmpty(widget feishu.Widget) bool { return len(widget.OpenIDs) == 0 && blank(widget.Value) }

// fill converts the fields of the header, which is row 0, or of an entry row.
func (c *converter) fill(fields []Field, row int) (map[string]any, error) {
	model := map[string]any{}
	for _, field := range fields {
		value, from, err := c.value(field, row)
		if err != nil {
			return nil, err
		}
		if value == "" {
			continue
		}
		c.lines = append(c.lines, Line{Row: row, Key: field.Key, Title: field.Title, Value: value, From: from})
		group, name, property := field.name()
		target := model
		if group != "" {
			inner, ok := model[group].(map[string]any)
			if !ok {
				inner = map[string]any{}
				model[group] = inner
			}
			target = inner
		}
		switch {
		case property != "":
			target[name] = map[string]any{property: value}
		case slices.Contains([]string{KindAmount, KindQuantity, KindPrice, KindRate}, field.Kind):
			target[name] = json.Number(value)
		case field.Kind == KindBool:
			target[name] = value == strconv.FormatBool(true)
		default:
			target[name] = value
		}
	}
	return model, nil
}

// value returns what Kingdee gets for a field. It is empty when the field is
// left out or has a problem.
func (c *converter) value(field Field, row int) (value, from string, err error) {
	switch field.Source {
	case SourceFixed:
		if field.Kind == KindRate {
			value, _ = rate(field.Value) // Validate has checked it
			return value, "", nil
		}
		return field.Value, "", nil
	case SourceApproval, SourceDepartment:
		value, err = c.approvalValue(field)
		return value, "", err
	}
	found, known := c.find(field.Value, row)
	switch {
	case !known:
		c.report(CodeFieldChanged, "飞书表单里没有%s了，请在“审批表单”中重新选择“%s”的来源", c.widgetName(field.Value), field.Title)
		return "", "", nil
	case !found.fits(field.Kind):
		c.report(CodeFieldChanged, "%s的类型 %s 不能用于“%s”，内容的结构是 %s", found.label, found.Type, field.Title, shape(found.Value))
		return "", "", nil
	case field.Kind == KindAmount && c.repeats(found, row):
		c.report(CodeAmountRepeated, "“%s”取的是主表的%s，每一行明细都会写入同一个金额，请改选明细里的金额栏位", field.Title, found.label)
		return "", "", nil
	case (field.Kind == KindQuantity || field.Kind == KindPrice) && c.repeats(found, row):
		c.report(CodeAmountRepeated, "“%s”取的是主表的%s，每一行明细都会写入同一个数，请改选明细里的栏位", field.Title, found.label)
		return "", "", nil
	case found.empty:
		if field.needed() {
			c.report(CodeValueMissing, "%s是空的，但“%s”必填", found.label, field.Title)
		}
		return "", "", nil
	}
	switch field.Kind {
	case KindAmount:
		if amount, ok := c.amount(found); ok {
			value = formatCents(amount)
		}
		return value, "", nil
	case KindQuantity, KindPrice:
		return c.factor(found, field), "", nil
	case KindRate:
		return c.taxRate(found, field), "", nil
	case KindDate:
		if day, ok := date(found.Value); ok {
			return day, "", nil
		}
		c.reportInvalid(found, field)
		return "", "", nil
	case KindText:
		return c.text(found, field), "", nil
	}
	return c.baseData(found, field)
}

func (c *converter) reportInvalid(found cell, field Field) {
	c.report(CodeValueInvalid, "%s的内容不能用于“%s”", found.label, field.Title)
}

// approvalValue reads what the approval itself knows.
func (c *converter) approvalValue(field Field) (string, error) {
	missing := func(what string) (string, error) {
		if field.Required {
			c.report(CodeValueMissing, "审批没有%s，但“%s”必填", what, field.Title)
		}
		return "", nil
	}
	switch field.Value {
	case InfoSerial:
		if c.instance.SerialNumber == "" {
			return missing("审批编号")
		}
		return c.instance.SerialNumber, nil
	case InfoEndDate:
		if c.instance.EndedAt.IsZero() {
			return missing("通过日期")
		}
		return c.instance.EndedAt.In(transport.ChinaTime).Format(dateLayout), nil
	}
	if c.instance.ApplicantOpenID == "" {
		return missing("发起人")
	}
	employee, err := c.solved(c.data.Employee(c.ctx, c.instance.ApplicantOpenID))
	if err != nil || employee == "" || field.Source != SourceDepartment {
		return employee, err
	}
	return c.solved(c.data.PostedDepartment(c.ctx, employee))
}

// solved reports the problem of a lookup.
func (c *converter) solved(code string, problem *Problem, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if problem != nil {
		c.add(*problem)
		return "", nil
	}
	return code, nil
}

// text writes a widget as a string.
func (c *converter) text(found cell, field Field) string {
	switch found.Type {
	case "date":
		if day, ok := date(found.Value); ok {
			return day
		}
	case "amount":
		if _, ok := c.amount(found); !ok {
			return ""
		}
		fallthrough
	case "number", "formula":
		if value, ok := number(found.Value); ok {
			if text, ok := plainNumber(value); ok {
				return text
			}
			c.report(CodeValueInvalid, "%s超过 15 位，数字栏位会丢失后面的数字，请在飞书改用文本栏位", found.label)
			return ""
		}
	default:
		if list, ok := texts(found.Value); ok {
			return strings.Join(list, "、")
		}
	}
	c.reportInvalid(found, field)
	return ""
}

// amount reads an amount in cents. Only amount fields have a currency; it has
// to be CNY.
func (c *converter) amount(found cell) (int64, bool) {
	if !c.inCNY(found) {
		return 0, false
	}
	value, ok := cents(found.Value)
	if !ok {
		c.report(CodeValueInvalid, "%s不是有效的金额", found.label)
	}
	return value, ok
}

func (c *converter) inCNY(found cell) bool {
	if found.Type != "amount" {
		return true
	}
	switch code := currencyOf(found.Currency, found.Ext); code {
	case currency:
		return true
	case "":
		c.report(CodeCurrency, "读不出币种：%s，currency 的结构是 %s，ext 的结构是 %s", found.label, shape(found.Currency), shape(found.Ext))
	default:
		c.report(CodeCurrency, "%s不是人民币（%s）", found.label, code)
	}
	return false
}

// factor reads a quantity or a price. Neither is rounded to cents. A price may
// be 0, for a free item.
func (c *converter) factor(found cell, field Field) string {
	if !c.inCNY(found) {
		return ""
	}
	value, ok := number(found.Value)
	if ok && (value.Sign() > 0 || field.Kind == KindPrice && value.Sign() == 0) {
		if text, ok := plainNumber(value); ok && (text != "0" || value.Sign() == 0) {
			return text
		}
	}
	c.reportInvalid(found, field)
	return ""
}

func (c *converter) taxRate(found cell, field Field) string {
	text := strings.TrimSpace(string(found.Value))
	if list, ok := texts(found.Value); ok && len(list) == 1 {
		text = list[0]
	}
	value, ok := rate(text)
	if !ok {
		c.report(CodeValueInvalid, "%s的内容不能用于“%s”，要填百分数，如 13，不能填 0.13", found.label, field.Title)
	}
	return value
}

// checkPrices compares the total of the form with what Kingdee will calculate:
// the quantity times the price of each row. They may differ by one cent.
func (c *converter) checkPrices(entries []map[string]any) {
	quantity, price := c.config.entryOf(KindQuantity), c.config.entryOf(KindPrice)
	if price == nil || quantity == nil || c.config.TotalWidget == "" {
		return
	}
	found, known := c.find(c.config.TotalWidget, 0)
	switch {
	case !known || !found.fits(KindAmount):
		c.report(CodeFieldChanged, "飞书表单里没有%s了，或者它不再是金额，请在“审批表单”中重新选择合计核对的栏位", c.widgetName(c.config.TotalWidget))
		return
	case found.empty:
		c.report(CodeValueMissing, "%s是空的，不能核对合计", c.widgetName(c.config.TotalWidget))
		return
	}
	total, ok := c.amount(found)
	if !ok {
		return
	}
	var sum int64
	for _, entry := range entries {
		product := big.NewRat(1, 1)
		for _, field := range []*Field{quantity, price} {
			_, name, _ := field.name()
			text, _ := entry[name].(json.Number)
			factor, ok := new(big.Rat).SetString(text.String())
			if !ok {
				return // reported already
			}
			product.Mul(product, factor)
		}
		amount, ok := roundCents(product)
		if !ok {
			c.report(CodeValueInvalid, "明细的数量乘以含税单价超出范围")
			return
		}
		sum += amount
	}
	if difference := sum - total; difference < -1 || difference > 1 {
		c.report(CodeTotalMismatch, "%s与明细“数量 × 含税单价”的合计不一致", c.widgetName(c.config.TotalWidget))
	}
}

// baseData looks up the one person, department or option that was chosen.
func (c *converter) baseData(found cell, field Field) (code, from string, err error) {
	var chosen []string
	ok := true
	switch field.Kind {
	case KindEmployee:
		chosen = found.OpenIDs
	case KindDepartment:
		var departments []struct {
			OpenID string `json:"open_id"`
		}
		ok = json.Unmarshal(unwrap(found.Value), &departments) == nil
		for _, department := range departments {
			chosen = append(chosen, department.OpenID)
		}
	default:
		chosen, ok = texts(found.Value)
	}
	if !ok || len(chosen) == 0 || slices.Contains(chosen, "") {
		c.reportInvalid(found, field)
		return "", "", nil
	}
	if len(chosen) > 1 {
		c.report(CodeValueInvalid, "%s只能选一个，才能用于“%s”", found.label, field.Title)
		return "", "", nil
	}
	switch field.Kind {
	case KindEmployee:
		code, err = c.solved(c.data.Employee(c.ctx, chosen[0]))
		return code, "", err
	case KindDepartment:
		code, name, problem, err := c.data.Department(c.ctx, chosen[0])
		code, err = c.solved(code, problem, err)
		return code, name, err
	}
	code, err = c.solved(c.data.Named(c.ctx, field.Kind, chosen[0]))
	return code, chosen[0], err
}

// checkTotal compares the total of the form with the sum of its detail rows.
func (c *converter) checkTotal() {
	totalID, amountID := c.config.TotalWidget, c.config.DetailAmount
	if totalID == "" || amountID == "" {
		return
	}
	read := func(id string, row int) (value int64, empty, ok bool) {
		found, known := c.find(id, row)
		if !known || !found.fits(KindAmount) || c.repeats(found, row) {
			c.report(CodeFieldChanged, "飞书表单里没有%s了，或者它不再是金额，请在“审批表单”中重新选择合计核对的栏位", c.widgetName(id))
			return 0, false, false
		}
		if found.empty {
			return 0, true, true
		}
		value, ok = c.amount(found)
		return value, false, ok
	}
	total, empty, valid := read(totalID, 0)
	if empty {
		c.report(CodeValueMissing, "%s是空的，不能核对合计", c.widgetName(totalID))
		valid = false
	}
	var sum int64
	for row := 1; row <= c.rowCount(); row++ {
		value, _, ok := read(amountID, row)
		sum += value
		valid = valid && ok
	}
	if valid && sum != total {
		c.report(CodeTotalMismatch, "%s与明细%s的合计不一致", c.widgetName(totalID), c.widgetName(amountID))
	}
}
