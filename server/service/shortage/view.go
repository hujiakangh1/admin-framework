package shortage

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

const (
	maxDays         = 365
	defaultPageSize = 50
	maxRows         = 100 // of one page and of every list in a reply
	shownReceipts   = 10
	shownCandidates = 10
)

// Invalid is an error that is shown to the user as it is.
type Invalid string

func (e Invalid) Error() string { return string(e) }

func invalid(format string, args ...any) error { return Invalid(fmt.Sprintf(format, args...)) }

// View answers questions about one snapshot. All totals are counted here, so
// that nobody else, a language model least of all, has to add anything up.
type View struct {
	Snapshot *model.Snapshot
	Result   *model.Result
	Source   string // mock or kingdee
	LoadedAt time.Time

	materials map[string]model.Material
	explain   *explainer
}

func NewView(s *model.Snapshot, source string, loadedAt time.Time) *View {
	v := &View{Snapshot: s, Result: Calculate(s), Source: source, LoadedAt: loadedAt, materials: map[string]model.Material{}}
	for _, m := range s.Materials {
		v.materials[m.Code] = m
	}
	v.explain = newExplainer(s, nil)
	return v
}

// ListQuery asks for shortages. Days counts from the base date, today
// included, and adds what is overdue; it replaces From and To.
type ListQuery struct {
	Days     int    `json:"days" form:"days"`
	From     string `json:"from" form:"from"`
	To       string `json:"to" form:"to"`
	Order    string `json:"order" form:"order"`
	Material string `json:"material" form:"material"` // a code or a name, of a material or a product
	Reason   string `json:"reason" form:"reason"`
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"pageSize" form:"pageSize"`
}

type OrderCount struct {
	Order    string     `json:"order"`
	NeedDate model.Date `json:"needDate"` // the first
	Lines    int        `json:"lines"`
}

type ReasonCount struct {
	Code  model.ReasonCode `json:"code"`
	Name  string           `json:"name"`
	Lines int              `json:"lines"` // with this main reason
}

// List is one page of shortages. Everything from Summary to ByReason leaves
// the reason of the query aside.
type List struct {
	BaseDate  model.Date    `json:"baseDate"`
	Days      int           `json:"days,omitempty"` // as asked
	From      model.Date    `json:"from"`
	To        model.Date    `json:"to"`
	Summary   Summary       `json:"summary"`
	Overdue   int           `json:"overdue"`
	ByOrder   []OrderCount  `json:"byOrder"`
	ByReason  []ReasonCount `json:"byReason"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated"` // more lines than this page holds
	Lines     []model.Line  `json:"lines"`
	Note      string        `json:"note"` // why there is no line
}

func (v *View) List(q ListQuery) (List, error) {
	filter, err := v.filter(&q)
	if err != nil {
		return List{}, err
	}
	reason := filter.Reason
	filter.Reason = ""
	found := Select(v.Result, filter)
	list := List{BaseDate: v.Snapshot.BaseDate, Days: q.Days, From: filter.From, To: filter.To, Summary: Summarize(found), ByOrder: []OrderCount{}, ByReason: []ReasonCount{}}
	orders, reasons := map[string]int{}, map[model.ReasonCode]int{}
	for _, line := range found {
		if line.Overdue {
			list.Overdue++
		}
		if _, ok := orders[line.Order]; !ok {
			orders[line.Order] = len(list.ByOrder)
			list.ByOrder = append(list.ByOrder, OrderCount{Order: line.Order, NeedDate: line.NeedDate})
		}
		list.ByOrder[orders[line.Order]].Lines++
		reasons[line.Reasons[0].Code]++
	}
	for _, code := range priority {
		if reasons[code] > 0 {
			list.ByReason = append(list.ByReason, ReasonCount{Code: code, Name: model.ReasonNames[code], Lines: reasons[code]})
		}
	}
	if len(found) == 0 {
		list.Note = v.whyNone(filter)
	}
	filter.Reason = reason
	found = Select(v.Result, filter)
	list.Total = len(found)
	if list.Total == 0 && list.Note == "" {
		list.Note = fmt.Sprintf("没有原因是“%s”的缺料。", model.ReasonNames[reason])
	}
	start := min((max(q.Page, 1)-1)*q.PageSize, len(found))
	end := min(start+q.PageSize, len(found))
	list.Truncated = end-start < len(found)
	list.Lines = slices.Clone(found[start:end])
	if list.Lines == nil {
		list.Lines = []model.Line{}
	}
	for i := range list.Lines {
		list.Lines[i].Allocations = nil
	}
	return list, nil
}

func (v *View) filter(q *ListQuery) (Filter, error) {
	var f Filter
	if q.Page < 0 || q.PageSize < 0 || q.Page > 1_000_000 {
		return f, invalid("分页参数不正确")
	}
	q.PageSize = min(cmp.Or(q.PageSize, defaultPageSize), maxRows)
	switch {
	case q.Days < 0 || q.Days > maxDays:
		return f, invalid("天数须在 1 到 %d 之间", maxDays)
	case q.Days > 0 && (q.From != "" || q.To != ""):
		return f, invalid("天数和起止日期只能填一种")
	case q.Days > 0:
		f = NextDays(v.Snapshot.BaseDate, q.Days)
	}
	for _, one := range []struct {
		text string
		date *model.Date
	}{{q.From, &f.From}, {q.To, &f.To}} {
		if one.text != "" {
			day, err := model.ParseDate(one.text)
			if err != nil {
				return f, invalid("%s", err)
			}
			*one.date = day
		}
	}
	if f.To != 0 && f.From > f.To {
		return f, invalid("开始日期不能晚于结束日期")
	}
	if q.Reason != "" {
		f.Reason = model.ReasonCode(q.Reason)
		if model.ReasonNames[f.Reason] == "" {
			return f, invalid("没有这种原因：%s", q.Reason)
		}
	}
	f.Order = strings.TrimSpace(q.Order)
	if i := slices.IndexFunc(v.Snapshot.Orders, func(o model.ProductionOrder) bool { return strings.EqualFold(o.Number, f.Order) }); i >= 0 {
		f.Order = v.Snapshot.Orders[i].Number
	}
	if strings.TrimSpace(q.Material) != "" {
		m, err := v.material(q.Material)
		if err != nil {
			return f, err
		}
		f.Material = m.Code
		if slices.ContainsFunc(v.Snapshot.Orders, func(o model.ProductionOrder) bool { return o.Product == m.Code }) {
			f.Material, f.Product = "", m.Code
		}
	}
	return f, nil
}

// material finds a material by its code, its name or a part of its name.
func (v *View) material(text string) (model.Material, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return model.Material{}, invalid("请写明物料编码或名称")
	}
	matches := func(match func(model.Material) bool) (found []model.Material) {
		for _, m := range v.Snapshot.Materials {
			if match(m) {
				found = append(found, m)
			}
		}
		return found
	}
	for _, match := range []func(model.Material) bool{
		func(m model.Material) bool { return strings.EqualFold(m.Code, text) },
		func(m model.Material) bool { return m.Name == text },
		func(m model.Material) bool { return strings.Contains(m.Name, text) },
	} {
		found := matches(match)
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			var names []string
			for _, m := range found[:min(len(found), shownCandidates)] {
				names = append(names, strings.TrimSpace(m.Code+" "+m.Name+" "+m.Spec))
			}
			return model.Material{}, invalid("有 %d 个物料符合“%s”，请写明编码：%s", len(found), text, strings.Join(names, "、"))
		}
	}
	return model.Material{}, invalid("没有物料 %s", text)
}

var endedStatuses = map[model.OrderStatus]string{model.Finished: "已完工", model.Closed: "已结案", model.Canceled: "已作废"}

// whyNone explains an empty list.
func (v *View) whyNone(f Filter) string {
	if f.Order == "" {
		if f.Material+f.Product != "" {
			return fmt.Sprintf("%s 在查询范围内没有缺料。", v.label(f.Material+f.Product))
		}
		return "查询范围内没有缺料。"
	}
	i := slices.IndexFunc(v.Snapshot.Orders, func(o model.ProductionOrder) bool { return o.Number == f.Order })
	if i < 0 {
		return fmt.Sprintf("数据中没有生产订单 %s。", f.Order)
	}
	if ended := endedStatuses[v.Snapshot.Orders[i].Status]; ended != "" {
		return fmt.Sprintf("生产订单 %s %s，不再需要物料，不缺料。", f.Order, ended)
	}
	if other := Select(v.Result, Filter{Order: f.Order, Material: f.Material, Product: f.Product}); len(other) > 0 {
		return fmt.Sprintf("生产订单 %s 有缺料，但需求日期 %s 不在查询的日期内。", f.Order, other[0].NeedDate)
	}
	if f.Material == "" {
		return fmt.Sprintf("生产订单 %s 不缺料。", f.Order)
	}
	for _, line := range v.Result.Lines {
		if line.Order == f.Order && line.Material == f.Material {
			return fmt.Sprintf("生产订单 %s（用料清单 %s）的 %s 需要 %s，已分配 %s，不缺料。供应来自：%s。",
				f.Order, line.List, v.label(f.Material), line.Demand, line.Allocated, strings.Join(origins(line.Allocations), "、"))
		}
	}
	for _, r := range v.Snapshot.Requirements {
		if r.Order == f.Order && r.Material == f.Material {
			return fmt.Sprintf("生产订单 %s（用料清单 %s）的 %s 应发 %s，已领 %s，已经领完，不缺料。", f.Order, r.Number, v.label(f.Material), r.Required, r.Issued)
		}
	}
	return fmt.Sprintf("生产订单 %s 的用料清单里没有物料 %s，不需要它，不缺料。", f.Order, v.label(f.Material))
}

func (v *View) label(code string) string {
	return strings.TrimSpace(code + " " + v.materials[code].Name)
}

func origins(allocations []model.Allocation) (texts []string) {
	var stock model.Qty
	for _, a := range allocations {
		if a.Kind == model.FromStock {
			stock += a.Qty
		} else {
			texts = append(texts, fmt.Sprintf("采购订单 %s（%s 到货）%s", a.Number, a.Date, a.Qty))
		}
	}
	if stock > 0 {
		texts = slices.Insert(texts, 0, "库存 "+stock.String())
	}
	return texts
}

// DetailQuery names one line of a material list.
type DetailQuery struct {
	Order string `json:"order" form:"order"`
	List  string `json:"list" form:"list"`
	Line  int    `json:"line" form:"line"`
}

// Detail returns one line with its allocations.
func (v *View) Detail(q DetailQuery) (model.Line, error) {
	for _, line := range v.Result.Lines {
		if line.Order == q.Order && line.List == q.List && line.Line == q.Line {
			return line, nil
		}
	}
	return model.Line{}, invalid("没有找到这条需求，数据可能已经更新，请刷新")
}

type MaterialQuery struct {
	Material string `json:"material" form:"material"`
}

// Supply is what one material has and who needs it.
type Supply struct {
	Material     model.Material       `json:"material"`
	Usable       model.Qty            `json:"usable"`
	Inspecting   model.Qty            `json:"inspecting"`
	Frozen       model.Qty            `json:"frozen"`
	OnOrder      model.Qty            `json:"onOrder"`      // open purchases that have not arrived
	NotConverted model.Qty            `json:"notConverted"` // planned purchases without an order
	Stocks       []model.Stock        `json:"stocks"`
	Purchases    []model.Purchase     `json:"purchases"`
	Plans        []model.PlannedOrder `json:"plans"`
	Demands      []Demand             `json:"demands"`
	Truncated    bool                 `json:"truncated"`
}

type Demand struct {
	Order     string     `json:"order"`
	NeedDate  model.Date `json:"needDate"`
	Demand    model.Qty  `json:"demand"`
	Allocated model.Qty  `json:"allocated"`
	Short     model.Qty  `json:"short"`
}

func (v *View) Supply(q MaterialQuery) (Supply, error) {
	m, err := v.material(q.Material)
	if err != nil {
		return Supply{}, err
	}
	s := Supply{Material: m, Stocks: []model.Stock{}, Purchases: []model.Purchase{}, Plans: []model.PlannedOrder{}, Demands: []Demand{}}
	for _, k := range v.Snapshot.Stocks {
		if k.Material != m.Code {
			continue
		}
		s.Stocks = append(s.Stocks, k)
		switch k.Status {
		case model.Usable:
			s.Usable += k.Qty
		case model.Inspecting:
			s.Inspecting += k.Qty
		case model.Frozen:
			s.Frozen += k.Qty
		}
	}
	for _, p := range v.Snapshot.Purchases {
		if p.Material == m.Code {
			s.Purchases = append(s.Purchases, p)
			if p.Status == model.Open {
				s.OnOrder += p.Open
			}
		}
	}
	for _, p := range v.Snapshot.Plans {
		if p.Material == m.Code {
			s.Plans = append(s.Plans, p)
			if p.Kind == model.Purchased {
				s.NotConverted += p.Qty - p.Converted
			}
		}
	}
	for _, line := range v.Result.Lines {
		if line.Material == m.Code {
			s.Demands = append(s.Demands, Demand{Order: line.Order, NeedDate: line.NeedDate, Demand: line.Demand, Allocated: line.Allocated, Short: line.Short})
		}
	}
	slices.SortFunc(s.Stocks, func(a, b model.Stock) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), cmp.Compare(a.Warehouse, b.Warehouse), cmp.Compare(a.Lot, b.Lot))
	})
	slices.SortFunc(s.Purchases, func(a, b model.Purchase) int {
		return cmp.Or(cmp.Compare(a.Expected, b.Expected), cmp.Compare(a.Number, b.Number), cmp.Compare(a.Line, b.Line))
	})
	slices.SortFunc(s.Plans, func(a, b model.PlannedOrder) int {
		return cmp.Or(cmp.Compare(a.Suggested, b.Suggested), cmp.Compare(a.Number, b.Number))
	})
	s.Stocks = limit(s.Stocks, &s.Truncated)
	s.Purchases = limit(s.Purchases, &s.Truncated)
	s.Plans = limit(s.Plans, &s.Truncated)
	s.Demands = limit(s.Demands, &s.Truncated)
	return s, nil
}

func limit[T any](rows []T, truncated *bool) []T {
	if len(rows) > maxRows {
		*truncated = true
		return rows[:maxRows]
	}
	return rows
}

// ChangeQuery needs at least one field.
type ChangeQuery struct {
	Number   string `json:"number" form:"number"`
	Product  string `json:"product" form:"product"`
	Material string `json:"material" form:"material"`
}

type Change struct {
	model.EngineeringChange
	ProductName  string `json:"productName"`
	MaterialName string `json:"materialName"`
	InForce      bool   `json:"inForce"` // approved and effective on the base date
}

type Changes struct {
	Changes   []Change `json:"changes"`
	Truncated bool     `json:"truncated"`
	Note      string   `json:"note"`
}

func (v *View) Changes(q ChangeQuery) (Changes, error) {
	found := Changes{Changes: []Change{}}
	number := strings.TrimSpace(q.Number)
	var product, material string
	for _, one := range []struct {
		text string
		code *string
	}{{q.Product, &product}, {q.Material, &material}} {
		if strings.TrimSpace(one.text) != "" {
			m, err := v.material(one.text)
			if err != nil {
				return found, err
			}
			*one.code = m.Code
		}
	}
	if number+product+material == "" {
		return found, invalid("请写明变更单号、产品或物料")
	}
	for _, c := range v.Snapshot.Changes {
		if number != "" && !strings.EqualFold(c.Number, number) || product != "" && c.Product != product || material != "" && c.Material != material {
			continue
		}
		found.Changes = append(found.Changes, Change{
			EngineeringChange: c, ProductName: v.materials[c.Product].Name, MaterialName: v.materials[c.Material].Name,
			InForce: c.Approved && c.Effective <= v.Snapshot.BaseDate,
		})
	}
	slices.SortFunc(found.Changes, func(a, b Change) int {
		return cmp.Or(cmp.Compare(b.Effective, a.Effective), cmp.Compare(a.Number, b.Number), cmp.Compare(a.Material, b.Material))
	})
	found.Changes = limit(found.Changes, &found.Truncated)
	if len(found.Changes) == 0 {
		found.Note = "没有符合条件的工程变更。"
		if product+material == "" {
			found.Note = fmt.Sprintf("数据中没有工程变更 %s。", number)
		}
	}
	return found, nil
}

type PastReceipt struct {
	model.Receipt
	Days int `json:"days"` // from order to receipt
	Over int `json:"over"` // days beyond the lead time, negative when early
}

// History compares a material's lead time with its latest receipts.
type History struct {
	Material   model.Material `json:"material"`
	Receipts   []PastReceipt  `json:"receipts"` // latest first
	TooSlow    bool           `json:"tooSlow"`
	Conclusion string         `json:"conclusion"`
}

func (v *View) History(q MaterialQuery) (History, error) {
	m, err := v.material(q.Material)
	if err != nil {
		return History{}, err
	}
	h := History{Material: m, Receipts: []PastReceipt{}}
	all := v.explain.receipts[m.Code]
	for i := len(all) - 1; i >= max(0, len(all)-shownReceipts); i-- {
		days := int(all[i].Received - all[i].Ordered)
		h.Receipts = append(h.Receipts, PastReceipt{Receipt: all[i], Days: days, Over: days - m.LeadDays})
	}
	switch h.TooSlow = len(v.explain.tooSlow(m.Code)) > 0; {
	case h.TooSlow:
		h.Conclusion = fmt.Sprintf("最近 %d 次到货都比设定的 %d 天长，提前期设定偏短。", receiptsToJudge, m.LeadDays)
	case len(all) < receiptsToJudge:
		h.Conclusion = fmt.Sprintf("到货记录 %d 次，不足 %d 次，不能判断提前期是否准确。", len(all), receiptsToJudge)
	default:
		h.Conclusion = fmt.Sprintf("最近 %d 次到货没有都超过设定的 %d 天，不算提前期不准。", receiptsToJudge, m.LeadDays)
	}
	return h, nil
}
