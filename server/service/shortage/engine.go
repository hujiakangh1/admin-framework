// Package shortage calculates which production orders will run short of
// material, how much and why. The calculation uses nothing but its input: no
// database, no network and no language model.
package shortage

import (
	"cmp"
	"slices"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// Calculate gives the supply to all open orders, first needed first. Filters
// apply afterwards, because an order outside a filter still uses up supply.
// The snapshot must be valid.
func Calculate(s *model.Snapshot) *model.Result {
	result := &model.Result{BaseDate: s.BaseDate, Lines: demandLines(s)}
	supplies := supplyByMaterial(s)
	for i := range result.Lines {
		line := &result.Lines[i]
		if supply := supplies[line.Material]; supply != nil {
			supply.allocate(line)
		}
		line.Short = line.Demand - line.Allocated
	}
	explain := newExplainer(s, supplies)
	for i := range result.Lines {
		if line := &result.Lines[i]; line.Short > 0 {
			line.Reasons = explain.reasons(line)
			for j := range line.Reasons {
				line.Reasons[j].Name = model.ReasonNames[line.Reasons[j].Code]
				line.Reasons[j].Advice = advise(s.BaseDate, line, line.Reasons[j])
			}
		}
	}
	return result
}

func demandLines(s *model.Snapshot) []model.Line {
	open := map[string]model.ProductionOrder{}
	for _, o := range s.Orders {
		if o.Status == model.Planned || o.Status == model.Released || o.Status == model.Started {
			open[o.Number] = o
		}
	}
	materials := map[string]model.Material{}
	for _, m := range s.Materials {
		materials[m.Code] = m
	}
	lines := []model.Line{}
	for _, r := range s.Requirements {
		order, ok := open[r.Order]
		if !ok || r.Issued >= r.Required {
			continue
		}
		lines = append(lines, model.Line{
			Order: r.Order, List: r.Number, Line: r.Line,
			Product: order.Product, ProductName: materials[order.Product].Name,
			Material: r.Material, MaterialName: materials[r.Material].Name, Unit: materials[r.Material].Unit,
			NeedDate: r.NeedDate, Overdue: r.NeedDate < s.BaseDate,
			Required: r.Required, Issued: r.Issued, Demand: r.Required - r.Issued,
		})
	}
	slices.SortFunc(lines, func(a, b model.Line) int {
		return cmp.Or(cmp.Compare(a.NeedDate, b.NeedDate), cmp.Compare(a.Order, b.Order), cmp.Compare(a.List, b.List), cmp.Compare(a.Line, b.Line))
	})
	return lines
}

// supply is what one material has, in the order in which it is used. Left is
// what no line has got yet.
type supply struct {
	base      model.Date
	stocks    []stock
	purchases []purchase
	users     []user // first needed first
}

// user is a line that asked for the material.
type user struct {
	order, list       string
	line              int
	needed            model.Date
	demand, fromStock model.Qty
}

func (u user) after(line *model.Line) bool {
	return cmp.Or(cmp.Compare(u.needed, line.NeedDate), cmp.Compare(u.list, line.List), cmp.Compare(u.line, line.Line)) > 0
}

type stock struct {
	model.Stock
	left model.Qty
}

type purchase struct {
	model.Purchase
	left model.Qty
}

func supplyByMaterial(s *model.Snapshot) map[string]*supply {
	supplies := map[string]*supply{}
	of := func(material string) *supply {
		if supplies[material] == nil {
			supplies[material] = &supply{base: s.BaseDate}
		}
		return supplies[material]
	}
	for _, k := range s.Stocks {
		at := of(k.Material)
		at.stocks = append(at.stocks, stock{Stock: k, left: k.Qty})
	}
	for _, p := range s.Purchases {
		if p.Status == model.Open {
			at := of(p.Material)
			at.purchases = append(at.purchases, purchase{Purchase: p, left: p.Open})
		}
	}
	for _, at := range supplies {
		slices.SortFunc(at.stocks, func(a, b stock) int {
			return cmp.Or(cmp.Compare(a.Warehouse, b.Warehouse), cmp.Compare(a.Lot, b.Lot), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Status, b.Status), cmp.Compare(a.Qty, b.Qty))
		})
		slices.SortFunc(at.purchases, func(a, b purchase) int {
			return cmp.Or(cmp.Compare(a.Expected, b.Expected), cmp.Compare(a.Number, b.Number), cmp.Compare(a.Line, b.Line))
		})
	}
	return supplies
}

func (s *supply) allocate(line *model.Line) {
	take := func(left *model.Qty, from model.Allocation) {
		from.Qty = min(*left, line.Demand-line.Allocated)
		if from.Qty <= 0 {
			return
		}
		*left -= from.Qty
		line.Allocated += from.Qty
		line.Allocations = append(line.Allocations, from)
	}
	for i := range s.stocks {
		if k := &s.stocks[i]; k.Status == model.Usable {
			take(&k.left, model.Allocation{Kind: model.FromStock, Warehouse: k.Warehouse, Lot: k.Lot})
		}
	}
	s.users = append(s.users, user{order: line.Order, list: line.List, line: line.Line, needed: line.NeedDate, demand: line.Demand, fromStock: line.Allocated})
	for i := range s.purchases {
		if p := &s.purchases[i]; s.arrives(p, line.NeedDate) {
			take(&p.left, model.Allocation{Kind: model.FromPurchase, Number: p.Number, Line: p.Line, Date: p.Expected})
		}
	}
}

// arrives reports whether a purchase comes in time. One whose date has passed
// without a receipt cannot be relied on.
func (s *supply) arrives(p *purchase, needed model.Date) bool {
	return p.Expected >= s.base && p.Expected <= needed
}
