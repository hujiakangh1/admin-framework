package shortage

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func sample() *Snapshot {
	const day Date = 20000
	return &Snapshot{
		BaseDate:     day,
		Materials:    []Material{{Code: "P1", Kind: Made}, {Code: "M1", Kind: Purchased, LeadDays: 10}},
		BOM:          []BOMLine{{Number: "BOM1", Product: "P1", Material: "M1", Usage: Units(1), Effective: day}},
		Orders:       []ProductionOrder{{Number: "MO1", Product: "P1", Qty: Units(10), Status: Released, Start: day}},
		Requirements: []Requirement{{Number: "PB1", Line: 1, Order: "MO1", Material: "M1", Required: Units(10), Issued: Units(2), NeedDate: day}},
		Stocks:       []Stock{{Material: "M1", Warehouse: "W1", Qty: Units(1), Status: Usable}},
		Purchases:    []Purchase{{Number: "PO1", Line: 1, Material: "M1", Qty: Units(5), Open: Units(5), Ordered: day, Expected: day, Status: Open}},
		Plans:        []PlannedOrder{{Number: "PL1", Material: "M1", Kind: Purchased, Qty: Units(5), Suggested: day}},
		Changes:      []EngineeringChange{{Number: "EC1", Product: "P1", Material: "M1", Action: Added, Effective: day, Approved: true}},
		Receipts:     []Receipt{{Number: "RC1", Purchase: "PO0", Material: "M1", Ordered: day, Received: day + 3, Qty: Units(5)}},
	}
}

func TestValidateAcceptsCompleteData(t *testing.T) {
	require.NoError(t, sample().Validate())
}

func TestValidateRefusesUnusableData(t *testing.T) {
	for name, one := range map[string]struct {
		change func(*Snapshot)
		says   string
	}{
		"no base date":            {func(s *Snapshot) { s.BaseDate = 0 }, "基准日"},
		"material twice":          {func(s *Snapshot) { s.Materials = append(s.Materials, s.Materials[1]) }, "M1"},
		"material without code":   {func(s *Snapshot) { s.Materials[1].Code = "" }, "物料"},
		"unknown material kind":   {func(s *Snapshot) { s.Materials[1].Kind = "x" }, "M1"},
		"negative lead time":      {func(s *Snapshot) { s.Materials[1].LeadDays = -1 }, "M1"},
		"order twice":             {func(s *Snapshot) { s.Orders = append(s.Orders, s.Orders[0]) }, "MO1"},
		"unknown order status":    {func(s *Snapshot) { s.Orders[0].Status = "" }, "MO1"},
		"unknown product":         {func(s *Snapshot) { s.Orders[0].Product = "P9" }, "P9"},
		"requirement no order":    {func(s *Snapshot) { s.Requirements[0].Order = "MO9" }, "MO9"},
		"requirement no material": {func(s *Snapshot) { s.Requirements[0].Material = "M9" }, "M9"},
		"requirement no date":     {func(s *Snapshot) { s.Requirements[0].NeedDate = 0 }, "PB1"},
		"requirement twice":       {func(s *Snapshot) { s.Requirements = append(s.Requirements, s.Requirements[0]) }, "PB1"},
		"negative requirement":    {func(s *Snapshot) { s.Requirements[0].Required = -1 }, "PB1"},
		"negative stock":          {func(s *Snapshot) { s.Stocks[0].Qty = -1 }, "M1"},
		"unknown stock status":    {func(s *Snapshot) { s.Stocks[0].Status = "x" }, "M1"},
		"stock no material":       {func(s *Snapshot) { s.Stocks[0].Material = "M9" }, "M9"},
		"purchase no date":        {func(s *Snapshot) { s.Purchases[0].Expected = 0 }, "PO1"},
		"purchase twice":          {func(s *Snapshot) { s.Purchases = append(s.Purchases, s.Purchases[0]) }, "PO1"},
		"negative purchase":       {func(s *Snapshot) { s.Purchases[0].Open = -1 }, "PO1"},
		"unknown purchase status": {func(s *Snapshot) { s.Purchases[0].Status = "x" }, "PO1"},
		"converted too much":      {func(s *Snapshot) { s.Plans[0].Converted = Units(6) }, "PL1"},
		"unknown plan kind":       {func(s *Snapshot) { s.Plans[0].Kind = "x" }, "PL1"},
		"change no date":          {func(s *Snapshot) { s.Changes[0].Effective = 0 }, "EC1"},
		"unknown change action":   {func(s *Snapshot) { s.Changes[0].Action = "x" }, "EC1"},
		"received before ordered": {func(s *Snapshot) { s.Receipts[0].Received = s.Receipts[0].Ordered - 1 }, "RC1"},
		"bom no material":         {func(s *Snapshot) { s.BOM[0].Material = "M9" }, "M9"},
	} {
		t.Run(name, func(t *testing.T) {
			s := sample()
			one.change(s)
			require.ErrorContains(t, s.Validate(), one.says)
		})
	}
}

func TestValidateNeedsDocumentNumbers(t *testing.T) {
	for name, clear := range map[string]func(*Snapshot){
		"order":       func(s *Snapshot) { s.Orders[0].Number, s.Requirements[0].Order = "", "" },
		"requirement": func(s *Snapshot) { s.Requirements[0].Number = "" },
		"purchase":    func(s *Snapshot) { s.Purchases[0].Number = "" },
		"plan":        func(s *Snapshot) { s.Plans[0].Number = "" },
		"change":      func(s *Snapshot) { s.Changes[0].Number = "" },
		"receipt":     func(s *Snapshot) { s.Receipts[0].Number = "" },
	} {
		t.Run(name, func(t *testing.T) {
			s := sample()
			clear(s)
			require.ErrorContains(t, s.Validate(), "没有单号")
		})
	}
}

func TestValidateTellsLinesApart(t *testing.T) {
	s := sample()
	first, second := s.Requirements[0], s.Requirements[0]
	first.Number, first.Line = "PB1", 11
	second.Number, second.Line = "PB11", 1
	s.Requirements = []Requirement{first, second}
	require.NoError(t, s.Validate())
}

// Kingdee can hold more issued than required, and quantities returned to stock.
func TestValidateAcceptsOverIssue(t *testing.T) {
	s := sample()
	s.Requirements[0].Issued = Units(12)
	require.NoError(t, s.Validate())
}
