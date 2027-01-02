package shortage

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/stretchr/testify/require"
)

// lineOf returns the only line of an order.
func lineOf(t *testing.T, r *model.Result, order string) model.Line {
	t.Helper()
	i := slices.IndexFunc(r.Lines, func(l model.Line) bool { return l.Order == order })
	require.GreaterOrEqual(t, i, 0, order)
	return r.Lines[i]
}

func codes(line model.Line) (found []model.ReasonCode) {
	for _, r := range line.Reasons {
		found = append(found, r.Code)
	}
	return found
}

func numbers(reason model.Reason) (found []string) {
	for _, e := range reason.Evidence {
		found = append(found, e.Number)
	}
	return found
}

func reasonOf(t *testing.T, line model.Line, code model.ReasonCode) model.Reason {
	t.Helper()
	i := slices.Index(codes(line), code)
	require.GreaterOrEqual(t, i, 0, code)
	return line.Reasons[i]
}

func TestReasons(t *testing.T) {
	type list = []model.ReasonCode
	change := func(f fixture, edit func(*model.EngineeringChange)) fixture {
		edit(&f.Changes[0])
		return f
	}
	made := newFixture().need("O1", 3, 10).plan("PL1", 10, 0)
	made.Plans[0].Kind = model.Made
	short := func() fixture { return newFixture().need("O1", 3, 10) }

	for name, one := range map[string]struct {
		data fixture
		want list
	}{
		"nothing known":                 {short(), list{model.Unknown}},
		"purchase a day late":           {short().purchase("PO1", 4, 10), list{model.PurchaseLate}},
		"purchase expected yesterday":   {short().purchase("PO1", -1, 10), list{model.PurchaseLate}},
		"purchase in time but too few":  {short().purchase("PO1", 3, 4), list{model.Unknown}},
		"purchase with nothing left":    {short().purchase("PO1", 4, 0), list{model.Unknown}},
		"plan not converted":            {short().plan("PL1", 10, 0), list{model.NotPurchased}},
		"plan partly converted":         {short().plan("PL1", 10, 4), list{model.NotPurchased}},
		"plan fully converted":          {short().plan("PL1", 10, 10), list{model.Unknown}},
		"plan to make, not to buy":      {made, list{model.Unknown}},
		"stock given to another":        {short().need("O0", 2, 10).usable(10), list{model.StockTaken}},
		"stock too small anyway":        {short().need("O0", 2, 5).usable(9), list{model.Unknown}},
		"inspecting":                    {short().stock("A", 10, model.Inspecting, "Q1"), list{model.StockUnavailable}},
		"frozen":                        {short().stock("A", 10, model.Frozen, "Z1"), list{model.StockUnavailable}},
		"empty lot in inspection":       {short().stock("A", 0, model.Inspecting, "Q1"), list{model.Unknown}},
		"added and not stocked":         {short().added("EC1", 0), list{model.EngineeringChanged}},
		"added later":                   {short().added("EC1", 1), list{model.Unknown}},
		"added but partly stocked":      {short().added("EC1", 0).usable(4), list{model.Unknown}},
		"change not approved":           {change(short().added("EC1", 0), func(c *model.EngineeringChange) { c.Approved = false }), list{model.Unknown}},
		"change of the usage":           {change(short().added("EC1", 0), func(c *model.EngineeringChange) { c.Action = model.Modified }), list{model.Unknown}},
		"change of another product":     {change(short().added("EC1", 0), func(c *model.EngineeringChange) { c.Product = "M" }), list{model.Unknown}},
		"last three receipts too long":  {short().received(9, 11, 12, 11), list{model.LeadTimeWrong}},
		"one of the last three in time": {short().received(12, 12, 10, 12), list{model.Unknown}},
		"only two receipts":             {short().received(12, 12), list{model.Unknown}},
	} {
		t.Run(name, func(t *testing.T) {
			line := lineOf(t, one.data.calculate(t), "O1")
			require.Positive(t, line.Short)
			require.Equal(t, one.want, codes(line))
			require.True(t, line.Reasons[0].Primary)
		})
	}
}

func TestNoReasonWithoutAShortage(t *testing.T) {
	line := lineOf(t, newFixture().need("O1", 3, 10).usable(10).plan("PL1", 10, 0).purchase("PO1", 9, 5).calculate(t), "O1")
	require.Empty(t, line.Reasons)
}

func TestMainReason(t *testing.T) {
	type list = []model.ReasonCode
	short := func() fixture { return newFixture().need("O1", 3, 100) }
	for name, one := range map[string]struct {
		data fixture
		want list
	}{
		// 5 in inspection do not explain a shortage of 100.
		"covers all beats priority": {short().stock("A", 5, model.Inspecting, "Q1").purchase("PO1", 6, 100), list{model.PurchaseLate, model.StockUnavailable}},
		"all cover, by priority": {
			short().need("O0", 2, 100).usable(100).added("EC1", 0).stock("B", 100, model.Frozen, "Z1").purchase("PO1", 6, 100).plan("PL1", 100, 0).received(11, 11, 11),
			list{model.EngineeringChanged, model.StockUnavailable, model.PurchaseLate, model.NotPurchased, model.StockTaken, model.LeadTimeWrong},
		},
		"none covers all, the most":       {short().stock("A", 20, model.Frozen, "Z1").purchase("PO1", 6, 30).plan("PL1", 40, 0), list{model.NotPurchased, model.StockUnavailable, model.PurchaseLate}},
		"none covers all, the same":       {short().stock("A", 30, model.Frozen, "Z1").purchase("PO1", 6, 30), list{model.StockUnavailable, model.PurchaseLate}},
		"lead time is only the main last": {short().plan("PL1", 1, 0).received(11, 11, 11), list{model.NotPurchased, model.LeadTimeWrong}},
	} {
		t.Run(name, func(t *testing.T) {
			line := lineOf(t, one.data.calculate(t), "O1")
			require.Equal(t, one.want, codes(line))
			for i, reason := range line.Reasons {
				require.Equal(t, i == 0, reason.Primary)
			}
		})
	}
}

// The first line claims what it needs, the second gets what is left.
func TestSupplyExplainsEachUnitOnce(t *testing.T) {
	result := newFixture().need("O1", 3, 10).need("O2", 4, 10).
		purchase("PO1", 8, 12).stock("A", 14, model.Inspecting, "Q1").plan("PL1", 20, 5).calculate(t)
	for order, want := range map[string][]int64{"O1": {10, 10, 10}, "O2": {2, 4, 5}} {
		line := lineOf(t, result, order)
		for i, code := range []model.ReasonCode{model.PurchaseLate, model.StockUnavailable, model.NotPurchased} {
			reason := reasonOf(t, line, code)
			require.Equal(t, model.Units(want[i]), reason.Covers, "%s %s", order, code)
			require.Equal(t, model.Units(want[i]), reason.Evidence[0].Qty)
		}
	}
}

func TestLatePurchaseGivenToALaterOrder(t *testing.T) {
	result := newFixture().need("O1", 3, 10).need("O2", 8, 10).purchase("PO1", 5, 10).calculate(t)
	line := lineOf(t, result, "O1")
	require.Equal(t, []model.ReasonCode{model.PurchaseLate}, codes(line))
	require.Zero(t, line.Reasons[0].Covers)
	require.Equal(t, []model.Evidence{{Kind: model.ByPurchase, Number: "PO1", Line: 1, Date: base + 5, Days: 2}}, line.Reasons[0].Evidence)
}

func TestOnlyPurchasesThatHelpAreNamed(t *testing.T) {
	line := lineOf(t, newFixture().need("O1", 3, 10).purchase("PO1", 5, 10).purchase("PO2", 9, 50).calculate(t), "O1")
	require.Equal(t, []string{"PO1"}, numbers(line.Reasons[0]))
}

// Two lines of one order do not take stock from each other.
func TestAnOrderDoesNotTakeItsOwnStock(t *testing.T) {
	result := newFixture().need("O1", 3, 6).line("O1", 2, 3, 6).usable(10).calculate(t)
	require.Len(t, result.Lines, 2)
	require.Equal(t, model.Units(2), result.Lines[1].Short)
	require.Equal(t, []model.ReasonCode{model.Unknown}, codes(result.Lines[1]))
}

func TestEvidence(t *testing.T) {
	data := newFixture().need("O0", 1, 7).need("O1", 3, 10).usable(10).added("EC1", -4).
		stock("B", 2, model.Inspecting, "Q1").stock("C", 1, model.Frozen, "").purchase("PO1", -2, 3).plan("PL1", 5, 1).received(9, 11, 12, 13)
	line := lineOf(t, data.calculate(t), "O1")
	units := model.Units
	require.Equal(t, units(7), line.Short)
	for code, want := range map[model.ReasonCode][]model.Evidence{
		model.StockUnavailable: {
			{Kind: model.ByInspection, Number: "Q1", Warehouse: "W", Lot: "B", Qty: units(2)},
			{Kind: model.ByFreeze, Warehouse: "W", Lot: "C", Qty: units(1)},
		},
		model.PurchaseLate: {{Kind: model.ByPurchase, Number: "PO1", Line: 1, Qty: units(3), Date: base - 2, Days: 2}}, // two days overdue
		model.NotPurchased: {{Kind: model.ByPlan, Number: "PL1", Qty: units(4), Date: base}},
		model.StockTaken:   {{Kind: model.ByOrder, Number: "O0", Qty: units(7), Date: base + 1}},
		model.LeadTimeWrong: {
			{Kind: model.ByReceipt, Number: "RC2", Date: base - 90, Days: 11, LeadDays: 10},
			{Kind: model.ByReceipt, Number: "RC3", Date: base - 80, Days: 12, LeadDays: 10},
			{Kind: model.ByReceipt, Number: "RC4", Date: base - 70, Days: 13, LeadDays: 10},
		},
	} {
		require.Equal(t, want, reasonOf(t, line, code).Evidence, code)
	}
	line = lineOf(t, newFixture().need("O1", 3, 10).added("EC1", -4).calculate(t), "O1")
	require.Equal(t, []model.Evidence{{Kind: model.ByChange, Number: "EC1", Date: base - 4}}, line.Reasons[0].Evidence)
}

// The hand-derived answers, on their own base date and on another.
func TestEngineMatchesTheAnswers(t *testing.T) {
	shortages, distractors := readAnswers(t)
	for _, day := range []string{"2027-01-04", "2027-06-30"} {
		start, err := model.ParseDate(day)
		require.NoError(t, err)
		snapshot, err := source.NewMock(start, time.Now).Load(context.Background())
		require.NoError(t, err)

		found := map[[2]string]model.Line{}
		for _, line := range Calculate(snapshot).Lines {
			if line.Short > 0 {
				found[[2]string{line.Order, line.Material}] = line
			}
		}
		require.Len(t, found, len(shortages))
		for _, a := range shortages {
			line, ok := found[[2]string{a.Order, a.Material}]
			require.True(t, ok, a.ID)
			require.Equal(t, a.Short, line.Short, a.ID)
			require.Equal(t, a.Primary, string(line.Reasons[0].Code), a.ID)
			var secondary, documents []string
			for i, reason := range line.Reasons {
				if i > 0 {
					secondary = append(secondary, string(reason.Code))
				}
				documents = append(documents, numbers(reason)...)
			}
			require.ElementsMatch(t, a.Secondary, secondary, a.ID)
			require.ElementsMatch(t, a.Documents, documents, a.ID)
		}
		for _, a := range distractors {
			require.NotContains(t, found, [2]string{a.Order, a.Material}, a.ID)
		}
	}
}

// The repository does not hold the answers, so this only tells that a result
// has changed. Compare with the answers before changing the value.
func TestScenarioResultsHaveNotChanged(t *testing.T) {
	start, err := model.ParseDate("2027-01-04")
	require.NoError(t, err)
	snapshot, err := source.NewMock(start, time.Now).Load(context.Background())
	require.NoError(t, err)
	var results []string
	for _, line := range Calculate(snapshot).Lines {
		text := fmt.Sprintf("%s %s %s", line.Order, line.Material, line.Short)
		for _, reason := range line.Reasons {
			documents := numbers(reason)
			slices.Sort(documents)
			text += fmt.Sprintf(" %s %t %v", reason.Code, reason.Primary, documents)
		}
		results = append(results, text)
	}
	slices.Sort(results)
	require.Equal(t, "f57cfb2b5c13721a4cb47834f9aee1dced67dc3d35531619ebdd28200e68a662", fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(results, "\n")))))
}
