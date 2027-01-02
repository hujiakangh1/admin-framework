package shortage

import (
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

// Days in the tests count from this base date.
const base model.Date = 20000

// fixture builds small snapshots around the product P and the material M.
type fixture struct{ *model.Snapshot }

func newFixture() fixture {
	return fixture{&model.Snapshot{BaseDate: base, Materials: []model.Material{
		{Code: "P", Name: "产品", Unit: "台", Kind: model.Made}, {Code: "M", Name: "零件", Unit: "个", Kind: model.Purchased, LeadDays: 10},
	}}}
}

// need adds an order that needs qty of M on a day.
func (f fixture) need(order string, day int, qty int64) fixture {
	f.Orders = append(f.Orders, model.ProductionOrder{Number: order, Product: "P", Qty: model.Units(qty), Status: model.Released, Start: base.AddDays(day)})
	return f.line(order, 1, day, qty)
}

func (f fixture) line(order string, line, day int, qty int64) fixture {
	f.Requirements = append(f.Requirements, model.Requirement{
		Number: "L-" + order, Line: line, Order: order, Material: "M", Required: model.Units(qty), NeedDate: base.AddDays(day),
	})
	return f
}

func (f fixture) stock(lot string, qty int64, status model.StockStatus, source string) fixture {
	f.Stocks = append(f.Stocks, model.Stock{Material: "M", Warehouse: "W", Lot: lot, Qty: model.Units(qty), Status: status, Source: source})
	return f
}

func (f fixture) usable(qty int64) fixture { return f.stock("A", qty, model.Usable, "") }

func (f fixture) purchase(number string, day int, open int64) fixture {
	f.Purchases = append(f.Purchases, model.Purchase{
		Number: number, Line: 1, Material: "M", Qty: model.Units(open), Open: model.Units(open),
		Ordered: base - 30, Expected: base.AddDays(day), Status: model.Open,
	})
	return f
}

func (f fixture) plan(number string, qty, converted int64) fixture {
	f.Plans = append(f.Plans, model.PlannedOrder{Number: number, Material: "M", Kind: model.Purchased, Qty: model.Units(qty), Converted: model.Units(converted), Suggested: base})
	return f
}

func (f fixture) added(number string, day int) fixture {
	f.Changes = append(f.Changes, model.EngineeringChange{Number: number, Product: "P", Material: "M", Action: model.Added, Effective: base.AddDays(day), Approved: true})
	return f
}

// received adds receipts that took these days, oldest first.
func (f fixture) received(days ...int) fixture {
	for i, took := range days {
		day := base.AddDays(-100 + 10*i)
		f.Receipts = append(f.Receipts, model.Receipt{Number: "RC" + string(rune('1'+i)), Purchase: "PO0", Material: "M", Ordered: day.AddDays(-took), Received: day, Qty: model.Units(1)})
	}
	return f
}

func (f fixture) calculate(t *testing.T) *model.Result {
	t.Helper()
	require.NoError(t, f.Validate())
	return Calculate(f.Snapshot)
}

// short maps each order to its shortage of M in whole units.
func short(t *testing.T, r *model.Result) map[string]int64 {
	t.Helper()
	found := map[string]int64{}
	for _, line := range r.Lines {
		require.Zero(t, line.Short%model.Units(1))
		found[line.Order] += int64(line.Short / model.Units(1))
	}
	return found
}
