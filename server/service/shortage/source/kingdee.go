package source

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	batchSize = 100 // values in one IN filter
	// receiptDays is how far back receipts are read.
	receiptDays = 365
)

// Querier is all that this package can do with Kingdee.
type Querier interface {
	Query(ctx context.Context, q kingdee.BillQuery) ([][]any, error)
}

// Kingdee reads the open production orders and everything that belongs to
// their materials. It fails as a whole when any part cannot be read.
type Kingdee struct {
	client Querier
	fields Fields
	now    func() time.Time
}

func NewKingdee(client Querier, fields Fields, now func() time.Time) *Kingdee {
	return &Kingdee{client: client, fields: fields, now: now}
}

func (k *Kingdee) Load(ctx context.Context) (*shortage.Snapshot, error) {
	s := &shortage.Snapshot{BaseDate: shortage.DateOf(k.now())}
	if err := k.load(ctx, s); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("金蝶数据不完整：%w", err)
	}
	return s, nil
}

func (k *Kingdee) load(ctx context.Context, s *shortage.Snapshot) error {
	// Ended orders are left out by name, so that an unknown status still shows
	// up and is reported.
	ended := except(k.fields.Orders, "status", string(shortage.Finished), string(shortage.Closed), string(shortage.Canceled))
	numbers, products, needed, all := names{}, names{}, names{}, names{}
	err := k.each(ctx, orders, ended, func(r *row) {
		o := shortage.ProductionOrder{
			Number: r.text("number"), Product: r.text("product"), Qty: r.qty("qty"),
			Status: shortage.OrderStatus(r.value("status")), Start: r.date("start"), Finish: r.date("finish"),
		}
		numbers.add(o.Number)
		products.add(o.Product)
		s.Orders = append(s.Orders, o)
	})
	if err != nil || len(s.Orders) == 0 {
		return err
	}
	err = k.eachOf(ctx, requirements, "order", numbers, "", func(r *row) {
		q := shortage.Requirement{
			Number: r.text("number"), Line: r.whole("line"), Order: r.text("order"), Material: r.text("material"),
			Required: r.qty("required"), Issued: r.qty("issued"), NeedDate: r.date("needDate"),
		}
		needed.add(q.Material)
		s.Requirements = append(s.Requirements, q)
	})
	if err != nil {
		return err
	}
	err = k.eachOf(ctx, bom, "product", products, "", func(r *row) {
		b := shortage.BOMLine{
			Number: r.text("number"), Product: r.text("product"), Material: r.text("material"),
			Usage: r.qty("usage"), Effective: r.date("effective"), Change: r.text("change"),
		}
		all.add(b.Material)
		s.BOM = append(s.BOM, b)
	})
	if err != nil {
		return err
	}
	err = k.eachOf(ctx, changes, "product", products, "", func(r *row) {
		c := shortage.EngineeringChange{
			Number: r.text("number"), Product: r.text("product"), Material: r.text("material"),
			Action: shortage.ChangeAction(r.value("action")), Effective: r.date("effective"), Approved: r.value("approved") == "true",
		}
		all.add(c.Material)
		s.Changes = append(s.Changes, c)
	})
	if err != nil {
		return err
	}
	err = k.eachOf(ctx, stocks, "material", needed, "", func(r *row) {
		s.Stocks = append(s.Stocks, shortage.Stock{
			Material: r.text("material"), Warehouse: r.text("warehouse"), Lot: r.text("lot"), Qty: r.qty("qty"),
			Status: shortage.StockStatus(r.value("status")), Source: r.text("source"),
		})
	})
	if err != nil {
		return err
	}
	closed := except(k.fields.Purchases, "status", string(shortage.PurchaseClosed))
	err = k.eachOf(ctx, purchases, "material", needed, closed, func(r *row) {
		s.Purchases = append(s.Purchases, shortage.Purchase{
			Number: r.text("number"), Line: r.whole("line"), Material: r.text("material"), Supplier: r.text("supplier"),
			Qty: r.qty("qty"), Open: r.qty("open"), Ordered: r.date("ordered"), Expected: r.date("expected"),
			Status: shortage.PurchaseStatus(r.value("status")),
		})
	})
	if err != nil {
		return err
	}
	err = k.eachOf(ctx, plans, "material", needed, "", func(r *row) {
		s.Plans = append(s.Plans, shortage.PlannedOrder{
			Number: r.text("number"), Material: r.text("material"), Kind: shortage.MaterialKind(r.value("kind")),
			Qty: r.qty("qty"), Converted: r.qty("converted"), Suggested: r.date("suggested"),
		})
	})
	if err != nil {
		return err
	}
	recent := k.fields.Receipts.Fields["received"] + " >= " + kingdee.Quote(s.BaseDate.AddDays(-receiptDays).String())
	err = k.eachOf(ctx, receipts, "material", needed, recent, func(r *row) {
		s.Receipts = append(s.Receipts, shortage.Receipt{
			Number: r.text("number"), Purchase: r.text("purchase"), Material: r.text("material"),
			Ordered: r.date("ordered"), Received: r.date("received"), Qty: r.qty("qty"),
		})
	})
	if err != nil {
		return err
	}
	maps.Copy(all, products)
	maps.Copy(all, needed)
	return k.eachOf(ctx, materials, "code", all, "", func(r *row) {
		s.Materials = append(s.Materials, shortage.Material{
			Code: r.text("code"), Name: r.text("name"), Spec: r.text("spec"), Unit: r.text("unit"),
			Kind: shortage.MaterialKind(r.value("kind")), LeadDays: r.whole("leadDays"),
		})
	})
}

type names map[string]bool

func (n names) add(name string) { n[name] = true }

// except is a filter that leaves out the rows with one of our values.
func except(form Form, field string, values ...string) string {
	var theirs []string
	for _, code := range slices.Sorted(maps.Keys(form.Values[field])) {
		if slices.Contains(values, form.Values[field][code]) {
			theirs = append(theirs, code)
		}
	}
	if len(theirs) == 0 {
		return ""
	}
	return form.Fields[field] + " NOT IN (" + quoted(theirs) + ")"
}

func quoted(values []string) string {
	literals := make([]string, len(values))
	for i, value := range values {
		literals[i] = kingdee.Quote(value)
	}
	return strings.Join(literals, ",")
}

// eachOf reads the rows whose field is one of the wanted names.
func (k *Kingdee) eachOf(ctx context.Context, s *section, field string, wanted names, filter string, use func(*row)) error {
	column := s.form(&k.fields).Fields[field]
	for batch := range slices.Chunk(slices.Sorted(maps.Keys(wanted)), batchSize) {
		in := column + " IN (" + quoted(batch) + ")"
		if filter != "" {
			in += " AND " + filter
		}
		if err := k.each(ctx, s, in, use); err != nil {
			return err
		}
	}
	return nil
}

// each queries one form and hands over its rows.
func (k *Kingdee) each(ctx context.Context, s *section, filter string, use func(*row)) error {
	form := s.form(&k.fields)
	var fields []string // ours, in the order of the columns
	columns := []string{form.Key}
	for _, field := range slices.Concat(s.required, s.optional) {
		if form.Fields[field] != "" {
			fields = append(fields, field)
			columns = append(columns, form.Fields[field])
		}
	}
	filters := []string{}
	if form.Filter != "" {
		filters = append(filters, "("+form.Filter+")")
	}
	if filter != "" {
		filters = append(filters, filter)
	}
	found, err := k.client.Query(ctx, kingdee.BillQuery{
		FormID: form.Form, FieldKeys: strings.Join(columns, ","),
		FilterString: strings.Join(filters, " AND "), OrderString: form.Key + " ASC",
	})
	if err != nil {
		return fmt.Errorf("读取%s失败：%w", s.title, explain(ctx, err))
	}
	seen := map[string]bool{}
	for _, cells := range found {
		r := &row{form: form, cells: map[string]string{}}
		key := kingdee.CellString(cells, 0)
		for i, field := range fields {
			r.cells[field] = kingdee.CellString(cells, i+1)
		}
		if key == "" || seen[key] {
			return fmt.Errorf("%s有重复的行，请检查 %s.key 是不是每行唯一", s.title, s.name)
		}
		seen[key] = true
		if use(r); r.err != nil {
			return fmt.Errorf("%s %s%s", s.title, r.cells["number"], r.err)
		}
	}
	return nil
}

// explain keeps Kingdee's own words, which can hold business data, out of the
// error.
func explain(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch transport.ClassOf(err) {
	case transport.ClassConnection:
		return errors.New("连接或登录不成功，请检查金蝶连接")
	case transport.ClassTransient:
		return errors.New("网络超时或金蝶繁忙，请稍后重试")
	default:
		return errors.New("金蝶拒绝了查询，请核对表单、字段和查询权限")
	}
}

// row converts the cells of one row and keeps the first problem.
type row struct {
	form  *Form
	cells map[string]string // by our field name
	err   error
}

func (r *row) fail(field, format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf("的 %s %s", field, fmt.Sprintf(format, args...))
	}
}

func (r *row) text(field string) string { return r.cells[field] }

func (r *row) qty(field string) shortage.Qty {
	qty, err := shortage.ParseQty(r.cells[field])
	if err != nil {
		r.fail(field, "不是数量")
	}
	return qty
}

// whole rounds up, so that part of a day counts as a day.
func (r *row) whole(field string) int {
	qty := r.qty(field)
	return int((qty + shortage.Units(1) - 1) / shortage.Units(1))
}

// date accepts an empty date. Validate refuses it where one is needed.
func (r *row) date(field string) shortage.Date {
	text := r.cells[field]
	if text == "" {
		return 0
	}
	if day, err := shortage.ParseDate(text); err == nil {
		return day
	}
	moment, err := transport.ParseChinaTime(text)
	if err != nil {
		r.fail(field, "不是日期")
		return 0
	}
	if moment.Year() <= 1900 { // an empty date of the database
		return 0
	}
	return shortage.DateOf(moment)
}

func (r *row) value(field string) string {
	value, ok := r.form.Values[field][r.cells[field]]
	if !ok {
		r.fail(field, "有没见过的值 %s，请在字段文件里补上对应关系", strconv.Quote(r.cells[field]))
	}
	return value
}
