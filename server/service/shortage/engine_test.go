package shortage

import (
	"fmt"
	"math/rand/v2"
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

type shorts = map[string]int64

func TestAllocation(t *testing.T) {
	for name, one := range map[string]struct {
		data fixture
		want shorts
	}{
		"nothing available":             {newFixture().need("O1", 3, 10), shorts{"O1": 10}},
		"stock exactly enough":          {newFixture().need("O1", 3, 10).usable(10), shorts{"O1": 0}},
		"arrives on the day":            {newFixture().need("O1", 3, 10).purchase("PO1", 3, 10), shorts{"O1": 0}},
		"arrives a day late":            {newFixture().need("O1", 3, 10).purchase("PO1", 4, 10), shorts{"O1": 10}},
		"arrives today":                 {newFixture().need("O1", 0, 10).purchase("PO1", 0, 10), shorts{"O1": 0}},
		"expected yesterday":            {newFixture().need("O1", 3, 10).purchase("PO1", -1, 10), shorts{"O1": 10}},
		"earlier date first":            {newFixture().need("O1", 5, 10).need("O2", 3, 10).usable(15), shorts{"O1": 5, "O2": 0}},
		"same day by number":            {newFixture().need("O2", 3, 10).need("O1", 3, 10).usable(15), shorts{"O1": 0, "O2": 5}},
		"late for one, in time for two": {newFixture().need("O1", 3, 10).need("O2", 8, 10).purchase("PO1", 5, 10), shorts{"O1": 10, "O2": 0}},
		"overdue takes stock first":     {newFixture().need("O1", 3, 10).need("O2", -2, 10).usable(10), shorts{"O1": 10, "O2": 0}},
		"not usable":                    {newFixture().need("O1", 3, 10).stock("A", 10, model.Inspecting, "Q1").stock("B", 10, model.Frozen, "Z1"), shorts{"O1": 10}},
		"several supplies":              {newFixture().need("O1", 9, 10).usable(3).purchase("PO1", 2, 3).purchase("PO2", 4, 3), shorts{"O1": 1}},
	} {
		t.Run(name, func(t *testing.T) { require.Equal(t, one.want, short(t, one.data.calculate(t))) })
	}
}

func TestStockIsUsedBeforePurchases(t *testing.T) {
	result := newFixture().need("O1", 9, 10).usable(4).purchase("PO2", 5, 5).purchase("PO1", 2, 3).calculate(t)
	require.Equal(t, []model.Allocation{
		{Kind: model.FromStock, Warehouse: "W", Lot: "A", Qty: model.Units(4)},
		{Kind: model.FromPurchase, Number: "PO1", Line: 1, Date: base + 2, Qty: model.Units(3)},
		{Kind: model.FromPurchase, Number: "PO2", Line: 1, Date: base + 5, Qty: model.Units(3)},
	}, result.Lines[0].Allocations)
}

func TestOnlyUnissuedDemandCounts(t *testing.T) {
	data := newFixture().need("O1", 3, 10).need("O2", 4, 10).need("O3", 5, 10).usable(4)
	data.Requirements[0].Issued = model.Units(12) // more than required
	data.Requirements[1].Issued = model.Units(10)
	data.Requirements[2].Issued = model.Units(5)
	result := data.calculate(t)
	require.Len(t, result.Lines, 1)
	line := result.Lines[0]
	require.Equal(t, []any{"O3", "L-O3", "P", "M", model.Units(5), model.Units(4), model.Units(1), false},
		[]any{line.Order, line.List, line.Product, line.Material, line.Demand, line.Allocated, line.Short, line.Overdue})
}

func TestOnlyOpenOrdersCount(t *testing.T) {
	for status, open := range map[model.OrderStatus]bool{
		model.Planned: true, model.Released: true, model.Started: true,
		model.Finished: false, model.Closed: false, model.Canceled: false,
	} {
		data := newFixture().need("O1", 3, 10)
		data.Orders[0].Status = status
		require.Equal(t, open, len(data.calculate(t).Lines) == 1, status)
	}
}

func TestClosedPurchasesDoNotArrive(t *testing.T) {
	data := newFixture().need("O1", 3, 10).purchase("PO1", 2, 10)
	data.Purchases[0].Status = model.PurchaseClosed
	require.Equal(t, shorts{"O1": 10}, short(t, data.calculate(t)))
}

func TestOverdueStartsBeforeTheBaseDate(t *testing.T) {
	result := newFixture().need("O1", -1, 10).need("O2", 0, 10).calculate(t)
	require.True(t, result.Lines[0].Overdue)
	require.False(t, result.Lines[1].Overdue)
}

func randomSnapshot(random *rand.Rand) fixture {
	f := newFixture()
	for i := range 1 + random.IntN(8) {
		f = f.need(fmt.Sprintf("O%d", i), random.IntN(12)-2, 1+random.Int64N(20))
	}
	for i := range random.IntN(4) {
		status := []model.StockStatus{model.Usable, model.Usable, model.Inspecting, model.Frozen}[random.IntN(4)]
		f = f.stock(fmt.Sprintf("A%d", i), random.Int64N(30), status, "")
	}
	for i := range random.IntN(5) {
		f = f.purchase(fmt.Sprintf("PO%d", i), random.IntN(16)-3, random.Int64N(20))
	}
	for i := range random.IntN(3) {
		f = f.plan(fmt.Sprintf("PL%d", i), 5+random.Int64N(20), random.Int64N(5))
	}
	return f
}

func TestSupplyIsNeverUsedTwice(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	shortages := 0
	for range 300 {
		data := randomSnapshot(random)
		result := data.calculate(t)
		used := map[string]model.Qty{}
		for _, line := range result.Lines {
			var allocated model.Qty
			for _, a := range line.Allocations {
				require.Positive(t, a.Qty)
				allocated += a.Qty
				used[a.Lot+a.Number] += a.Qty
			}
			require.Equal(t, allocated, line.Allocated)
			require.Equal(t, line.Demand-allocated, line.Short)
			require.GreaterOrEqual(t, line.Short, model.Qty(0))
		}
		for _, k := range data.Stocks {
			if k.Status != model.Usable {
				require.Zero(t, used[k.Lot])
			}
			require.LessOrEqual(t, used[k.Lot], k.Qty)
		}
		for _, p := range data.Purchases {
			require.LessOrEqual(t, used[p.Number], p.Open)
		}
		for _, line := range result.Lines {
			if line.Short == 0 {
				continue
			}
			shortages++
			for _, k := range data.Stocks { // nothing usable may be left over
				require.True(t, k.Status != model.Usable || used[k.Lot] == k.Qty)
			}
			for _, p := range data.Purchases {
				require.True(t, p.Expected > line.NeedDate || p.Expected < base || used[p.Number] == p.Open)
			}
		}
	}
	require.Greater(t, shortages, 100)
}

func TestResultDoesNotDependOnTheOrderOfTheData(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 100 {
		data := randomSnapshot(random).received(12, 13, 14).added("EC1", -1)
		want := data.calculate(t)
		shuffle(random, data.Orders)
		shuffle(random, data.Requirements)
		shuffle(random, data.Stocks)
		shuffle(random, data.Purchases)
		shuffle(random, data.Plans)
		shuffle(random, data.Receipts)
		require.Equal(t, want, data.calculate(t))
	}
}

func shuffle[T any](random *rand.Rand, rows []T) {
	random.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
}
