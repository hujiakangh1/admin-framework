// Command shortage-mockgen writes the mock data of the shortage analysis. The
// result is the same on every run. Run it from the server directory.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

const (
	outputFile = "service/shortage/source/mock-data.json"
	baseDate   = "2027-01-04"
	// The seed only decides details that no result depends on, such as lots,
	// warehouses, suppliers, receipt dates and the order of the rows.
	seed = 20270104
)

func main() {
	content, err := encode(generate())
	if err == nil {
		err = os.WriteFile(outputFile, content, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "模拟数据生成失败：", err)
		os.Exit(1)
	}
}

// generator collects the snapshot.
type generator struct {
	*shortage.Snapshot
	random *rand.Rand
}

func generate() *shortage.Snapshot {
	base, err := shortage.ParseDate(baseDate)
	if err != nil {
		panic(err)
	}
	g := generator{Snapshot: &shortage.Snapshot{BaseDate: base}, random: rand.New(rand.NewPCG(seed, seed))}
	g.addMaterials()
	g.addChanges()
	g.addBOM()
	g.addOrders()
	g.addSupply()
	g.addReceipts()
	shuffle(g.random, g.Orders)
	shuffle(g.random, g.Requirements)
	shuffle(g.random, g.Stocks)
	shuffle(g.random, g.Purchases)
	shuffle(g.random, g.Plans)
	shuffle(g.random, g.Receipts)
	return g.Snapshot
}

func (g generator) addMaterials() {
	for _, p := range products {
		g.Materials = append(g.Materials, shortage.Material{Code: p.code, Name: p.name, Spec: p.spec, Unit: "台", Kind: shortage.Made, LeadDays: 3})
	}
	for _, p := range parts {
		kind := shortage.Purchased
		if p.made {
			kind = shortage.Made
		}
		g.Materials = append(g.Materials, shortage.Material{Code: p.code, Name: p.name, Spec: p.spec, Unit: p.unit, Kind: kind, LeadDays: p.lead})
	}
}

func (g generator) addChanges() {
	for _, c := range changes {
		g.Changes = append(g.Changes, shortage.EngineeringChange{
			Number: "ECN-DEMO-" + c.number, Product: c.product, Material: c.material,
			Action: c.action, Effective: g.BaseDate.AddDays(c.effective), Approved: true,
		})
	}
}

func (g generator) addBOM() {
	for i, p := range products {
		for _, u := range append(append([]usage{}, commonUses...), p.uses...) {
			line := shortage.BOMLine{
				Number: fmt.Sprintf("BOM-DEMO-%04d", i+1), Product: p.code, Material: u.material,
				Usage: quantity(u.qty), Effective: g.BaseDate.AddDays(-200),
			}
			for _, c := range g.Changes {
				if c.Action == shortage.Added && c.Product == p.code && c.Material == u.material {
					line.Effective, line.Change = c.Effective, c.Number
				}
			}
			g.BOM = append(g.BOM, line)
		}
	}
}

// addOrders gives each order the BOM lines in force on its start date.
func (g generator) addOrders() {
	for _, o := range orders {
		start := g.BaseDate.AddDays(o.need)
		g.Orders = append(g.Orders, shortage.ProductionOrder{
			Number: "MO-DEMO-" + o.number, Product: o.product, Qty: shortage.Units(o.qty),
			Status: o.status, Start: start, Finish: start.AddDays(2 + g.random.IntN(4)),
		})
		line := 0
		for _, b := range g.BOM {
			if b.Product != o.product || b.Effective > start {
				continue
			}
			line++
			required := shortage.Qty(o.qty) * b.Usage
			var issued shortage.Qty
			if o.picked {
				issued = required
			}
			if qty, ok := o.issued[b.Material]; ok {
				issued = shortage.Units(qty)
			}
			g.Requirements = append(g.Requirements, shortage.Requirement{
				Number: "PB-DEMO-" + o.number, Line: line, Order: "MO-DEMO-" + o.number, Material: b.Material,
				Required: required, Issued: issued, NeedDate: start,
			})
		}
	}
}

func (g generator) addSupply() {
	lead := g.leadDays()
	for i, k := range stocks {
		g.Stocks = append(g.Stocks, shortage.Stock{
			Material: k.material, Warehouse: []string{"原料一仓", "原料二仓"}[g.random.IntN(2)],
			Lot: fmt.Sprintf("LOT-DEMO-%04d", 100+i*7+g.random.IntN(7)), Qty: shortage.Units(k.qty), Status: k.status, Source: k.source,
		})
	}
	for _, p := range purchases {
		g.Purchases = append(g.Purchases, shortage.Purchase{
			Number: "PO-DEMO-" + p.number, Line: 1, Material: p.material, Supplier: g.supplier(),
			Qty: shortage.Units(p.qty), Open: shortage.Units(p.open), Status: p.status,
			Ordered:  g.BaseDate.AddDays(min(p.expected-lead[p.material], -1)),
			Expected: g.BaseDate.AddDays(p.expected),
		})
	}
	for _, p := range plans {
		g.Plans = append(g.Plans, shortage.PlannedOrder{
			Number: "PL-DEMO-" + p.number, Material: p.material, Kind: p.kind,
			Qty: shortage.Units(p.qty), Converted: shortage.Units(p.converted), Suggested: g.BaseDate.AddDays(p.suggested),
		})
	}
}

// addReceipts works back from the latest receipt of each material. Numbers
// hold the material's digits and count up from the oldest receipt.
func (g generator) addReceipts() {
	lead := g.leadDays()
	for i, p := range parts {
		late, ok := delays[p.code]
		if !ok {
			late = usualDelays[g.random.IntN(len(usualDelays))]
		}
		received := g.BaseDate.AddDays(-10 - g.random.IntN(20))
		for n := len(late); n > 0; n-- {
			g.Receipts = append(g.Receipts, shortage.Receipt{
				Number: fmt.Sprintf("RC-DEMO-%s%d", p.code[3:], n), Purchase: fmt.Sprintf("PO-DEMO-%d", 1000+i*10+n), Material: p.code,
				Ordered: received.AddDays(-lead[p.code] - late[n-1]), Received: received, Qty: shortage.Units(int64(50 * (2 + g.random.IntN(6)))),
			})
			received = received.AddDays(-25 - g.random.IntN(15))
		}
	}
}

func (g generator) leadDays() map[string]int {
	lead := map[string]int{}
	for _, m := range g.Materials {
		lead[m.Code] = m.LeadDays
	}
	return lead
}

func (g generator) supplier() string {
	return "演示供应商" + []string{"甲", "乙", "丙", "丁"}[g.random.IntN(4)]
}

func quantity(text string) shortage.Qty {
	qty, err := shortage.ParseQty(text)
	if err != nil {
		panic(err)
	}
	return qty
}

func shuffle[T any](random *rand.Rand, rows []T) {
	random.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
}

// encode writes one row per line, so that a change shows up as such.
func encode(s *shortage.Snapshot) ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	raw = bytes.ReplaceAll(raw, []byte(`":[{`), []byte("\":[\n    {"))
	raw = bytes.ReplaceAll(raw, []byte(`},{`), []byte("},\n    {"))
	raw = bytes.ReplaceAll(raw, []byte(`}],"`), []byte("}\n  ],\n  \""))
	raw = bytes.ReplaceAll(raw, []byte(`}]}`), []byte("}\n  ]\n}"))
	raw = bytes.Replace(raw, []byte(`{"baseDate"`), []byte("{\n  \"baseDate\""), 1)
	raw = bytes.Replace(raw, []byte(`,"materials"`), []byte(",\n  \"materials\""), 1)
	return append(raw, '\n'), nil
}
