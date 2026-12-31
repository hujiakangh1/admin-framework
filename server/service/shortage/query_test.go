package shortage

import (
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

func orders(lines []model.Line) []string {
	found := []string{}
	for _, line := range lines {
		found = append(found, line.Order)
	}
	return found
}

func TestSelect(t *testing.T) {
	result := newFixture().need("O0", -3, 5).need("O1", 0, 10).need("O2", 13, 10).need("O3", 14, 10).need("O4", 1, 5).
		usable(20).purchase("PO1", 20, 3).calculate(t)
	// Stock covers O0, O1 and O4, so nothing else than O2 and O3 is short.
	require.Equal(t, []string{"O2", "O3"}, orders(Select(result, Filter{})))

	result = newFixture().need("O0", -3, 5).need("O1", 0, 10).need("O2", 13, 10).need("O3", 14, 10).purchase("PO1", 20, 3).calculate(t)
	for name, one := range map[string]struct {
		filter Filter
		want   []string
	}{
		"all":              {Filter{}, []string{"O0", "O1", "O2", "O3"}},
		"two weeks":        {NextDays(base, 14), []string{"O0", "O1", "O2"}},
		"without overdue":  {Filter{From: base, To: base + 13}, []string{"O1", "O2"}},
		"from":             {Filter{From: base + 13}, []string{"O2", "O3"}},
		"order":            {Filter{Order: "O2"}, []string{"O2"}},
		"material":         {Filter{Material: "M"}, []string{"O0", "O1", "O2", "O3"}},
		"another material": {Filter{Material: "P"}, []string{}},
		"reason":           {Filter{Reason: model.PurchaseLate}, []string{"O0", "O1", "O2", "O3"}},
		"another reason":   {Filter{Reason: model.StockTaken}, []string{}},
		"together":         {Filter{From: base, Order: "O0", Overdue: false}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			selected := Select(result, one.filter)
			require.Equal(t, one.want, orders(selected))
			for _, line := range selected { // a filter never changes a number
				require.Equal(t, lineOf(t, result, line.Order), line)
			}
		})
	}
}

// Secondary reasons count, or their shortages could not be found.
func TestSelectFindsSecondaryReasons(t *testing.T) {
	result := newFixture().need("O1", 3, 10).purchase("PO1", 6, 10).received(11, 11, 11).calculate(t)
	require.Len(t, Select(result, Filter{Reason: model.LeadTimeWrong}), 1)
}

func TestSummarize(t *testing.T) {
	result := newFixture().need("O2", 5, 10).line("O2", 2, 5, 10).need("O1", 3, 10).calculate(t)
	require.Equal(t, Summary{Orders: 2, Materials: 1, Earliest: base + 3}, Summarize(Select(result, Filter{})))
	require.Equal(t, Summary{}, Summarize(nil))
}

func TestLinesCarryNames(t *testing.T) {
	line := newFixture().need("O1", 3, 10).calculate(t).Lines[0]
	require.Equal(t, []string{"产品", "零件", "个"}, []string{line.ProductName, line.MaterialName, line.Unit})
}
