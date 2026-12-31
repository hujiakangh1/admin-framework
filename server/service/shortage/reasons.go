package shortage

import (
	"cmp"
	"slices"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// priority breaks ties between reasons, the first one wins.
var priority = []model.ReasonCode{
	model.EngineeringChanged, model.StockUnavailable, model.PurchaseLate,
	model.NotPurchased, model.StockTaken, model.LeadTimeWrong, model.Unknown,
}

// receiptsToJudge is how many receipts in a row have to exceed the lead time.
const receiptsToJudge = 3

// explainer finds the reasons of shortages. Lines have to come first needed
// first, after all supply was allocated: what could have covered a shortage
// is claimed line by line, so that no unit explains two shortages.
type explainer struct {
	base     model.Date
	supplies map[string]*supply
	plans    map[string][]plan
	changes  []model.EngineeringChange
	receipts map[string][]model.Receipt // oldest first
	leadDays map[string]int
}

type plan struct {
	model.PlannedOrder
	left model.Qty
}

func newExplainer(s *model.Snapshot, supplies map[string]*supply) *explainer {
	e := &explainer{
		base: s.BaseDate, supplies: supplies, plans: map[string][]plan{},
		receipts: map[string][]model.Receipt{}, leadDays: map[string]int{},
	}
	for _, m := range s.Materials {
		e.leadDays[m.Code] = m.LeadDays
	}
	for _, p := range s.Plans {
		if p.Kind == model.Purchased && p.Converted < p.Qty {
			e.plans[p.Material] = append(e.plans[p.Material], plan{PlannedOrder: p, left: p.Qty - p.Converted})
		}
	}
	for _, plans := range e.plans {
		slices.SortFunc(plans, func(a, b plan) int {
			return cmp.Or(cmp.Compare(a.Suggested, b.Suggested), cmp.Compare(a.Number, b.Number))
		})
	}
	for _, c := range s.Changes {
		if c.Approved && c.Action == model.Added && c.Effective <= s.BaseDate {
			e.changes = append(e.changes, c)
		}
	}
	slices.SortFunc(e.changes, func(a, b model.EngineeringChange) int {
		return cmp.Or(cmp.Compare(a.Effective, b.Effective), cmp.Compare(a.Number, b.Number))
	})
	for _, r := range s.Receipts {
		e.receipts[r.Material] = append(e.receipts[r.Material], r)
	}
	for _, receipts := range e.receipts {
		slices.SortFunc(receipts, func(a, b model.Receipt) int {
			return cmp.Or(cmp.Compare(a.Received, b.Received), cmp.Compare(a.Number, b.Number), cmp.Compare(a.Ordered, b.Ordered), cmp.Compare(a.Purchase, b.Purchase))
		})
	}
	return e
}

func (e *explainer) reasons(line *model.Line) []model.Reason {
	var found []model.Reason
	add := func(code model.ReasonCode, covers model.Qty, evidence []model.Evidence) {
		if len(evidence) > 0 {
			found = append(found, model.Reason{Code: code, Covers: covers, Evidence: evidence})
		}
	}
	add(model.EngineeringChanged, line.Short, e.changed(line))
	if at := e.supplies[line.Material]; at != nil {
		covers, evidence := at.unavailable(line)
		add(model.StockUnavailable, covers, evidence)
		covers, evidence = at.late(line)
		add(model.PurchaseLate, covers, evidence)
		add(model.StockTaken, line.Short, at.takenFrom(line))
	}
	covers, evidence := e.notPurchased(line)
	add(model.NotPurchased, covers, evidence)
	add(model.LeadTimeWrong, 0, e.tooSlow(line.Material))
	if len(found) == 0 {
		found = []model.Reason{{Code: model.Unknown, Evidence: []model.Evidence{}}}
	}
	// A reason never covers more than the shortage, so the largest coverage
	// comes first, whether or not it covers everything.
	byPriority := func(a, b model.Reason) int {
		return cmp.Compare(slices.Index(priority, a.Code), slices.Index(priority, b.Code))
	}
	slices.SortFunc(found, byPriority)
	main := 0
	for i := range found {
		if found[i].Covers > found[main].Covers {
			main = i
		}
	}
	found[main].Primary = true
	primary := found[main]
	return slices.Insert(slices.Delete(found, main, main+1), 0, primary)
}

// changed names the changes that added the material when none of it is there.
func (e *explainer) changed(line *model.Line) (evidence []model.Evidence) {
	if line.Allocated > 0 {
		return nil
	}
	for _, c := range e.changes {
		if c.Product == line.Product && c.Material == line.Material {
			evidence = append(evidence, model.Evidence{Kind: model.ByChange, Number: c.Number, Date: c.Effective})
		}
	}
	return evidence
}

// claim collects what could cover a shortage. Sources that help are named; if
// other shortages have used up all of them, every source is.
type claim struct {
	short, covers model.Qty
	helping, all  []model.Evidence
}

func (c *claim) add(left *model.Qty, evidence model.Evidence) {
	evidence.Qty = min(*left, c.short-c.covers)
	*left -= evidence.Qty
	c.covers += evidence.Qty
	c.all = append(c.all, evidence)
	if evidence.Qty > 0 {
		c.helping = append(c.helping, evidence)
	}
}

func (c *claim) result() (model.Qty, []model.Evidence) {
	if len(c.helping) > 0 {
		return c.covers, c.helping
	}
	return 0, c.all
}

func (s *supply) unavailable(line *model.Line) (model.Qty, []model.Evidence) {
	c := claim{short: line.Short}
	for i := range s.stocks {
		k := &s.stocks[i]
		if k.Status == model.Usable || k.Qty == 0 {
			continue
		}
		kind := model.ByInspection
		if k.Status == model.Frozen {
			kind = model.ByFreeze
		}
		c.add(&k.left, model.Evidence{Kind: kind, Number: k.Source, Warehouse: k.Warehouse, Lot: k.Lot})
	}
	return c.result()
}

func (s *supply) late(line *model.Line) (model.Qty, []model.Evidence) {
	c := claim{short: line.Short}
	for i := range s.purchases {
		p := &s.purchases[i]
		if p.Open == 0 || s.arrives(p, line.NeedDate) {
			continue
		}
		days := p.Expected - line.NeedDate
		if p.Expected < s.base {
			days = s.base - p.Expected
		}
		c.add(&p.left, model.Evidence{Kind: model.ByPurchase, Number: p.Number, Line: p.Line, Date: p.Expected, Days: int(days)})
	}
	return c.result()
}

func (e *explainer) notPurchased(line *model.Line) (model.Qty, []model.Evidence) {
	c := claim{short: line.Short}
	plans := e.plans[line.Material]
	for i := range plans {
		c.add(&plans[i].left, model.Evidence{Kind: model.ByPlan, Number: plans[i].Number, Date: plans[i].Suggested})
	}
	return c.result()
}

// takenFrom names the orders that got the stock, if there would have been
// enough for this one.
func (s *supply) takenFrom(line *model.Line) (evidence []model.Evidence) {
	var usable, own model.Qty
	for _, k := range s.stocks {
		if k.Status == model.Usable {
			usable += k.Qty
		}
	}
	for _, u := range s.users {
		if u.order == line.Order && !u.after(line) {
			own += u.demand
		}
	}
	if usable < own {
		return nil
	}
	for _, u := range s.users {
		if u.order == line.Order || u.fromStock == 0 {
			continue
		}
		if last := len(evidence) - 1; last >= 0 && evidence[last].Number == u.order {
			evidence[last].Qty += u.fromStock
			continue
		}
		evidence = append(evidence, model.Evidence{Kind: model.ByOrder, Number: u.order, Qty: u.fromStock, Date: u.needed})
	}
	return evidence
}

// tooSlow names the latest receipts if all of them exceeded the lead time.
func (e *explainer) tooSlow(material string) (evidence []model.Evidence) {
	receipts := e.receipts[material]
	if len(receipts) < receiptsToJudge {
		return nil
	}
	lead := e.leadDays[material]
	for _, r := range receipts[len(receipts)-receiptsToJudge:] {
		days := int(r.Received - r.Ordered)
		if days <= lead {
			return nil
		}
		evidence = append(evidence, model.Evidence{Kind: model.ByReceipt, Number: r.Number, Date: r.Received, Days: days, LeadDays: lead})
	}
	return evidence
}
