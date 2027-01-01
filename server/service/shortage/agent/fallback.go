package agent

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
)

// fallback words the results that the model asked for, or finds out from the
// question itself what to query.
func (r *run) fallback() string {
	if wantsChange.MatchString(plain(r.in.Question)) {
		return strings.TrimSpace("我只能查询，不能修改任何单据。\n\n" + r.findings())
	}
	return r.findings()
}

func (r *run) findings() string {
	if len(r.good) == 0 {
		name, arguments := r.guess()
		if problem, failed := r.query(ByCode, name, arguments).(failure); failed {
			return problem.Error + "。"
		}
	}
	var texts []string
	for _, value := range r.good {
		if text := describe(value); !slices.Contains(texts, text) {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n\n")
}

var (
	period = regexp.MustCompile(`(?:未来|接下来|今后|往后|之后)\s*的?\s*(\d{1,3}|[一二两三四五六七八九十]+)\s*个?\s*(天|日|周|星期|礼拜|月)`)
	unitOf = map[string]int{"天": 1, "日": 1, "周": 7, "星期": 7, "礼拜": 7, "月": 30}

	aboutChanges = regexp.MustCompile(`变更|ecn`)
	aboutHistory = regexp.MustCompile(`提前期|到货记录|历史到货|到货天数|到货历史`)
	aboutSupply  = regexp.MustCompile(`库存|采购|在途|供应|计划订单`)

	// wantsChange finds questions that want a document changed.
	changing    = `(?:改|调整|推迟|延后|提前(?:[^期]|$)|删|关闭|作废|审核|提交|下推|转成|新建|创建|新增|下个?采购)`
	wantsChange = regexp.MustCompile(`(?:把|将).*` + changing + `|(?:帮我|帮忙|麻烦你?|请你?)\s*` + changing + `|^\s*(?:修改|删除|审核|提交|关闭|作废|下推|新建|创建)`)
)

// guess picks the query for a question by the numbers and names in it.
func (r *run) guess() (tool string, arguments json.RawMessage) {
	data, question := r.in.View.Snapshot, plain(r.in.Question)
	var orders, changes, materials []string
	for _, o := range data.Orders {
		orders = append(orders, o.Number)
	}
	for _, c := range data.Changes {
		changes = append(changes, c.Number)
	}
	names := map[string]string{}
	for _, m := range data.Materials {
		materials = append(materials, m.Code)
		names[m.Name] = m.Code
	}
	a := shortagesArguments{Order: longest(question, orders), Material: longest(question, materials)}
	change := longest(question, changes)
	if a.Order+a.Material+change == "" {
		if tool, material := aboutDocument(data, question); material != "" {
			return tool, json.RawMessage(encode(map[string]string{"material": material}))
		}
	}
	if a.Material == "" {
		var known []string
		for name := range names {
			known = append(known, name)
		}
		slices.Sort(known)
		a.Material = names[longest(question, known)]
	}
	for _, id := range scan(question).identifiers {
		if a.Order != "" && a.Material != "" || change != "" || slices.ContainsFunc(slices.Concat(orders, materials), func(k string) bool { return plain(k) == id }) {
			continue
		}
		// Unknown numbers are looked up too, so that the answer says so.
		id = strings.ToUpper(id)
		if like := likeness(id, changes); like > likeness(id, orders) && like > likeness(id, materials) {
			change = id
		} else if a.Material == "" && likeness(id, materials) > likeness(id, orders) {
			a.Material = id
		} else if a.Order == "" {
			a.Order = id
		}
	}
	if m := period.FindStringSubmatch(question); m != nil {
		count, err := strconv.Atoi(m[1])
		if err != nil {
			count = chineseNumber(m[1])
		}
		a.Days = count * unitOf[m[2]]
	}
	switch {
	case change != "":
		return ChangesTool, json.RawMessage(encode(map[string]string{"number": change}))
	case a.Material != "" && a.Order == "" && aboutChanges.MatchString(question):
		return ChangesTool, json.RawMessage(encode(map[string]string{"material": a.Material}))
	case a.Material != "" && a.Order == "" && aboutHistory.MatchString(question):
		return HistoryTool, json.RawMessage(encode(map[string]string{"material": a.Material}))
	case a.Material != "" && a.Order == "" && aboutSupply.MatchString(question) && !strings.Contains(question, "缺"):
		return SupplyTool, json.RawMessage(encode(map[string]string{"material": a.Material}))
	}
	return ShortagesTool, json.RawMessage(encode(a))
}

// aboutDocument finds the material of a supply document that a question
// names, and the query that shows the document.
func aboutDocument(data *model.Snapshot, question string) (tool, material string) {
	supply, receipts := map[string]string{}, map[string]string{}
	for _, k := range data.Stocks {
		supply[k.Source] = k.Material
	}
	for _, p := range data.Purchases {
		supply[p.Number] = p.Material
	}
	for _, p := range data.Plans {
		supply[p.Number] = p.Material
	}
	for _, one := range data.Receipts {
		receipts[one.Number] = one.Material
	}
	delete(supply, "") // usable stock names no document
	if material = supply[longest(question, slices.Collect(maps.Keys(supply)))]; material != "" {
		return SupplyTool, material
	}
	return HistoryTool, receipts[longest(question, slices.Collect(maps.Keys(receipts)))]
}

// longest returns the longest name that a question mentions.
func longest(question string, names []string) (found string) {
	for _, name := range names {
		if len(name) > len(found) && mentions(question, plain(name)) {
			found = name
		}
	}
	return found
}

// likeness is how many first characters a number shares with known ones.
func likeness(id string, known []string) (most int) {
	for _, one := range known {
		n := 0
		for n < min(len(id), len(one)) && id[n] == one[n] {
			n++
		}
		most = max(most, n)
	}
	return most
}

func describe(value any) string {
	switch v := value.(type) {
	case shortage.List:
		return describeList(v)
	case shortage.Supply:
		return describeSupply(v)
	case shortage.Changes:
		return describeChanges(v)
	case shortage.History:
		return describeHistory(v)
	}
	return ""
}

func describeList(l shortage.List) string {
	if l.Total == 0 {
		return l.Note
	}
	var b strings.Builder
	switch {
	case l.Days > 0:
		fmt.Fprintf(&b, "未来 %d 天（%s 至 %s，含之前已逾期的需求），", l.Days, l.From, l.To)
	case l.From != 0 && l.To != 0:
		fmt.Fprintf(&b, "需求日期 %s 至 %s，", l.From, l.To)
	case l.From != 0:
		fmt.Fprintf(&b, "需求日期从 %s 起，", l.From)
	case l.To != 0:
		fmt.Fprintf(&b, "需求日期到 %s 为止，", l.To)
	}
	fmt.Fprintf(&b, "共 %d 条缺料，涉及 %d 张生产订单、%d 种物料，最早影响日期 %s", l.Total, l.Summary.Orders, l.Summary.Materials, l.Summary.Earliest)
	if l.Overdue > 0 {
		fmt.Fprintf(&b, "，其中 %d 条已逾期", l.Overdue)
	}
	b.WriteString("。\n")
	for _, line := range l.Lines {
		overdue := ""
		if line.Overdue {
			overdue = "，已逾期"
		}
		fmt.Fprintf(&b, "\n- 生产订单 %s 的 %s %s 缺 %s，需求日期 %s%s。\n", line.Order, line.Material, line.MaterialName, amountOf(line.Short, line.Unit), line.NeedDate, overdue)
		for _, reason := range line.Reasons {
			rank := "次要原因"
			if reason.Primary {
				rank = "主要原因"
			}
			var evidence []string
			for _, e := range reason.Evidence {
				evidence = append(evidence, describeEvidence(e, l.BaseDate, line.Unit))
			}
			basis := strings.Join(evidence, "；")
			if basis == "" {
				basis = "没有查到单据依据"
			}
			fmt.Fprintf(&b, "  - %s：%s。依据：%s。建议：%s\n", rank, reason.Name, basis, reason.Advice)
		}
	}
	if l.Truncated {
		fmt.Fprintf(&b, "\n这里只列出前 %d 条，请缩小日期或指定订单、物料。", len(l.Lines))
	}
	return strings.TrimSpace(b.String())
}

func describeEvidence(e model.Evidence, base model.Date, unit string) string {
	switch e.Kind {
	case model.ByChange:
		return fmt.Sprintf("工程变更 %s，%s 生效", e.Number, e.Date)
	case model.ByInspection, model.ByFreeze:
		name, state := "检验单", "待检"
		if e.Kind == model.ByFreeze {
			name, state = "冻结单", "冻结"
		}
		document := name + " " + e.Number
		if e.Number == "" {
			document = strings.TrimSpace("仓库 "+e.Warehouse+" "+e.Lot) + "（无单据号）"
		}
		return fmt.Sprintf("%s，%s %s", document, state, amountOf(e.Qty, unit))
	case model.ByPurchase:
		late := fmt.Sprintf("比需求晚 %d 天", e.Days)
		if e.Date < base {
			late = fmt.Sprintf("已过预计到货日 %d 天", e.Days)
		}
		return fmt.Sprintf("采购订单 %s，预计 %s 到货，%s", e.Number, e.Date, late)
	case model.ByPlan:
		return fmt.Sprintf("计划订单 %s，还有 %s 没有转采购", e.Number, amountOf(e.Qty, unit))
	case model.ByOrder:
		return fmt.Sprintf("生产订单 %s 已占用 %s", e.Number, amountOf(e.Qty, unit))
	case model.ByReceipt:
		return fmt.Sprintf("到货记录 %s，实际 %d 天，设定 %d 天", e.Number, e.Days, e.LeadDays)
	}
	return e.Number
}

func describeSupply(s shortage.Supply) string {
	unit := s.Material.Unit
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s：可用库存 %s，待检 %s，冻结 %s，采购未到货 %s，计划未转采购 %s。\n", s.Material.Code, s.Material.Name,
		amountOf(s.Usable, unit), amountOf(s.Inspecting, unit), amountOf(s.Frozen, unit), amountOf(s.OnOrder, unit), amountOf(s.NotConverted, unit))
	for _, k := range s.Stocks {
		if k.Status != model.Usable {
			fmt.Fprintf(&b, "\n- %s %s，仓库 %s，单据 %s", map[model.StockStatus]string{model.Inspecting: "待检", model.Frozen: "冻结"}[k.Status],
				amountOf(k.Qty, unit), k.Warehouse, cmp.Or(k.Source, "无单据号"))
		}
	}
	for _, p := range s.Purchases {
		closed := ""
		if p.Status != model.Open {
			closed = "，已关闭"
		}
		fmt.Fprintf(&b, "\n- 采购订单 %s，预计 %s 到货，未到 %s%s", p.Number, p.Expected, amountOf(p.Open, unit), closed)
	}
	for _, p := range s.Plans {
		fmt.Fprintf(&b, "\n- 计划订单 %s，计划 %s，已转 %s", p.Number, amountOf(p.Qty, unit), amountOf(p.Converted, unit))
	}
	for _, d := range s.Demands {
		fmt.Fprintf(&b, "\n- 生产订单 %s 在 %s 需要 %s，已分配 %s，缺 %s", d.Order, d.NeedDate, amountOf(d.Demand, unit), amountOf(d.Allocated, unit), amountOf(d.Short, unit))
	}
	return b.String()
}

func describeChanges(c shortage.Changes) string {
	if len(c.Changes) == 0 {
		return c.Note
	}
	actions := map[model.ChangeAction]string{model.Added: "新增", model.Removed: "取消", model.Modified: "修改"}
	var texts []string
	for _, one := range c.Changes {
		state := "尚未生效"
		if one.InForce {
			state = "已生效"
		} else if !one.Approved {
			state = "未审核"
		}
		texts = append(texts, fmt.Sprintf("- 工程变更 %s：产品 %s %s %s物料 %s %s，生效日期 %s，%s", one.Number, one.Product, one.ProductName,
			actions[one.Action], one.Material, one.MaterialName, one.Effective, state))
	}
	return strings.Join(texts, "\n")
}

func describeHistory(h shortage.History) string {
	text := fmt.Sprintf("%s %s：设定提前期 %d 天。%s", h.Material.Code, h.Material.Name, h.Material.LeadDays, h.Conclusion)
	for _, one := range h.Receipts {
		text += fmt.Sprintf("\n- 到货记录 %s（采购订单 %s），%s 到货，实际 %d 天", one.Number, one.Purchase, one.Received, one.Days)
	}
	return text
}

func amountOf(qty model.Qty, unit string) string { return strings.TrimSpace(qty.String() + " " + unit) }
