package shortage

import (
	"slices"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// Filter picks shortages. Empty fields do not restrict.
type Filter struct {
	From, To model.Date // both included
	Overdue  bool       // also those needed before the base date, whatever From is
	Order    string
	Material string
	Product  string
	Reason   model.ReasonCode // main or secondary
}

// NextDays covers a number of days from the base date on, today included, and
// what is overdue.
func NextDays(base model.Date, days int) Filter {
	return Filter{From: base, To: base.AddDays(days - 1), Overdue: true}
}

// Select returns the shortages that match, unchanged.
func Select(result *model.Result, f Filter) []model.Line {
	selected := []model.Line{}
	for _, line := range result.Lines {
		inTime := (f.From == 0 || line.NeedDate >= f.From) && (f.To == 0 || line.NeedDate <= f.To) || f.Overdue && line.Overdue
		if line.Short == 0 || !inTime ||
			f.Order != "" && line.Order != f.Order || f.Material != "" && line.Material != f.Material || f.Product != "" && line.Product != f.Product {
			continue
		}
		if f.Reason != "" && !slices.ContainsFunc(line.Reasons, func(r model.Reason) bool { return r.Code == f.Reason }) {
			continue
		}
		selected = append(selected, line)
	}
	return selected
}

type Summary struct {
	Orders    int        `json:"orders"`
	Materials int        `json:"materials"`
	Earliest  model.Date `json:"earliest"` // the first day with a shortage
}

func Summarize(lines []model.Line) Summary {
	var s Summary
	orders, materials := map[string]bool{}, map[string]bool{}
	for _, line := range lines {
		orders[line.Order], materials[line.Material] = true, true
		if s.Earliest == 0 || line.NeedDate < s.Earliest {
			s.Earliest = line.NeedDate
		}
	}
	s.Orders, s.Materials = len(orders), len(materials)
	return s
}
