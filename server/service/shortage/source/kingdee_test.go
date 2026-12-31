package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

const exampleFile = "kingdee-fields.example.json"

// testFields fills the example with made-up forms and fields. They are not the
// real Kingdee names, which have not been confirmed.
func testFields(t *testing.T) Fields {
	t.Helper()
	raw, err := os.ReadFile(exampleFile)
	require.NoError(t, err)
	var fields Fields
	require.NoError(t, json.Unmarshal(raw, &fields))
	for _, s := range sections {
		form := s.form(&fields)
		form.Form, form.Key = "T_"+s.name, "FKey"
		for field := range form.Fields {
			form.Fields[field] = "F_" + field
		}
		for field, known := range s.values {
			form.Values[field] = map[string]string{}
			for i, value := range known {
				form.Values[field][fmt.Sprint(i+1)] = value
			}
		}
	}
	require.NoError(t, fields.validate())
	return fields
}

func TestExampleFileNamesEverythingToFillIn(t *testing.T) {
	_, err := ReadFields(exampleFile)
	require.Error(t, err)
	for _, s := range sections {
		require.ErrorContains(t, err, s.name+".form")
		require.ErrorContains(t, err, s.name+".key")
		for _, field := range s.required {
			require.ErrorContains(t, err, s.name+".fields."+field)
		}
		for field := range s.values {
			require.ErrorContains(t, err, s.name+".values."+field)
		}
		for _, field := range s.optional {
			require.NotContains(t, err.Error(), s.name+".fields."+field+"、")
		}
	}
}

func TestReadFieldsRefusesMistakes(t *testing.T) {
	good := testFields(t)
	write := func(change func(map[string]any)) string {
		raw, err := json.Marshal(good)
		require.NoError(t, err)
		var file map[string]any
		require.NoError(t, json.Unmarshal(raw, &file))
		if change != nil {
			change(file)
		}
		raw, err = json.Marshal(file)
		require.NoError(t, err)
		path := filepath.Join(t.TempDir(), "fields.json")
		require.NoError(t, os.WriteFile(path, raw, 0o600))
		return path
	}
	orders := func(file map[string]any) map[string]any { return file["orders"].(map[string]any) }

	fields, err := ReadFields(write(nil))
	require.NoError(t, err)
	require.Equal(t, good, fields)

	for says, change := range map[string]func(map[string]any){
		"extra":                func(f map[string]any) { f["extra"] = 1 },
		"orders.fields.numbr":  func(f map[string]any) { orders(f)["fields"].(map[string]any)["numbr"] = "FBillNo" },
		"orders.fields.number": func(f map[string]any) { orders(f)["fields"].(map[string]any)["number"] = "FBillNo') OR (1=1" },
		"orders.key":           func(f map[string]any) { orders(f)["key"] = "FID DESC" },
		"orders.form":          func(f map[string]any) { orders(f)["form"] = "PRD MO" },
		"orders.values.status": func(f map[string]any) {
			orders(f)["values"].(map[string]any)["status"] = map[string]any{"1": "running"}
		},
		"stocks.values.warehouse": func(f map[string]any) {
			f["stocks"].(map[string]any)["values"].(map[string]any)["warehouse"] = map[string]any{}
		},
	} {
		_, err := ReadFields(write(change))
		require.ErrorContains(t, err, says)
	}
	_, err = ReadFields("missing.json")
	require.Error(t, err)
}

// fakeQuerier serves rows by form and applies the IN and NOT IN filters.
type fakeQuerier struct {
	t       *testing.T
	fields  Fields
	rows    map[string][]map[string]any // by section name, then by our field name
	fail    map[string]error
	queries []kingdee.BillQuery
}

var inFilter = regexp.MustCompile(`(F_\w+) (NOT )?IN \(([^)]*)\)`)

func (f *fakeQuerier) Query(_ context.Context, q kingdee.BillQuery) ([][]any, error) {
	f.queries = append(f.queries, q)
	name := strings.TrimPrefix(q.FormID, "T_")
	if err := f.fail[name]; err != nil {
		return nil, err
	}
	var result [][]any
	for i, row := range f.rows[name] {
		keep := true
		for _, m := range inFilter.FindAllStringSubmatch(q.FilterString, -1) {
			listed := strings.Contains(","+m[3]+",", fmt.Sprintf(",'%v',", row[strings.TrimPrefix(m[1], "F_")]))
			keep = keep && listed == (m[2] == "")
		}
		if !keep {
			continue
		}
		var cells []any
		for _, column := range strings.Split(q.FieldKeys, ",") {
			if column == "FKey" {
				cells = append(cells, json.Number(fmt.Sprint(i+1)))
				if key, ok := row["key"]; ok {
					cells[len(cells)-1] = key
				}
			} else {
				cells = append(cells, row[strings.TrimPrefix(column, "F_")])
			}
		}
		result = append(result, cells)
	}
	return result, nil
}

func (f *fakeQuerier) count(section string) int {
	n := 0
	for _, q := range f.queries {
		if q.FormID == "T_"+section {
			n++
		}
	}
	return n
}

const day = "T00:00:00"

func newFake(t *testing.T) *fakeQuerier {
	qty := func(text string) json.Number { return json.Number(text) }
	return &fakeQuerier{t: t, fields: testFields(t), fail: map[string]error{}, rows: map[string][]map[string]any{
		"materials": {
			{"code": "P1", "name": "产品", "unit": "台", "kind": "2", "leadDays": qty("0")},
			{"code": "M1", "name": "零件", "unit": "个", "kind": "1", "leadDays": qty("7.0000000000")},
			{"code": "M9", "name": "无关", "unit": "个", "kind": "1", "leadDays": qty("1")},
		},
		"bom": {{"number": "B1", "product": "P1", "material": "M1", "usage": qty("0.0150000000"), "effective": "2026-01-01" + day}},
		"orders": {
			{"number": "O1", "product": "P1", "qty": qty("10.0000000000"), "status": "2", "start": "2027-01-06" + day, "finish": nil},
			{"number": "O2", "product": "P1", "qty": qty("5"), "status": "5", "start": "2027-01-06" + day}, // closed
		},
		"requirements": {
			{"number": "R1", "line": qty("1"), "order": "O1", "material": "M1", "required": qty("10"), "issued": qty("2.5"), "needDate": "2027-01-06" + day},
			{"number": "R2", "line": qty("1"), "order": "O2", "material": "M1", "required": qty("5"), "issued": qty("0"), "needDate": "2027-01-06" + day},
		},
		"stocks":    {{"material": "M1", "warehouse": "一仓", "lot": "L1", "qty": qty("3"), "status": "2"}},
		"purchases": {{"number": "U1", "line": qty("2"), "material": "M1", "supplier": "S", "qty": qty("9"), "open": qty("4"), "ordered": "2026-12-20" + day, "expected": "2027-01-09" + day, "status": "1"}},
		"plans":     {{"number": "L1", "material": "M1", "kind": "1", "qty": qty("6"), "converted": qty("1"), "suggested": "2027-01-05" + day}},
		"changes":   {{"number": "E1", "product": "P1", "material": "M9", "action": "1", "effective": "2027-01-01" + day, "approved": "1"}},
		"receipts":  {{"number": "C1", "purchase": "U0", "material": "M1", "ordered": "2026-11-01" + day, "received": "2026-11-10" + day, "qty": qty("8")}},
	}}
}

func (f *fakeQuerier) source() *Kingdee {
	return NewKingdee(f, f.fields, func() time.Time { return time.Date(2027, 1, 4, 1, 0, 0, 0, time.UTC) })
}

func TestKingdeeReadsEverySection(t *testing.T) {
	fake := newFake(t)
	s, err := fake.source().Load(context.Background())
	require.NoError(t, err)
	half := shortage.Units(1) / 2
	require.Equal(t, &shortage.Snapshot{
		BaseDate: date(t, "2027-01-04"),
		Materials: []shortage.Material{
			{Code: "P1", Name: "产品", Unit: "台", Kind: shortage.Made},
			{Code: "M1", Name: "零件", Unit: "个", Kind: shortage.Purchased, LeadDays: 7},
			{Code: "M9", Name: "无关", Unit: "个", Kind: shortage.Purchased, LeadDays: 1}, // named by the change
		},
		BOM:          []shortage.BOMLine{{Number: "B1", Product: "P1", Material: "M1", Usage: shortage.Units(15) / 1000, Effective: date(t, "2026-01-01")}},
		Orders:       []shortage.ProductionOrder{{Number: "O1", Product: "P1", Qty: shortage.Units(10), Status: shortage.Released, Start: date(t, "2027-01-06")}},
		Requirements: []shortage.Requirement{{Number: "R1", Line: 1, Order: "O1", Material: "M1", Required: shortage.Units(10), Issued: shortage.Units(2) + half, NeedDate: date(t, "2027-01-06")}},
		Stocks:       []shortage.Stock{{Material: "M1", Warehouse: "一仓", Lot: "L1", Qty: shortage.Units(3), Status: shortage.Inspecting}},
		Purchases:    []shortage.Purchase{{Number: "U1", Line: 2, Material: "M1", Supplier: "S", Qty: shortage.Units(9), Open: shortage.Units(4), Ordered: date(t, "2026-12-20"), Expected: date(t, "2027-01-09"), Status: shortage.Open}},
		Plans:        []shortage.PlannedOrder{{Number: "L1", Material: "M1", Kind: shortage.Purchased, Qty: shortage.Units(6), Converted: shortage.Units(1), Suggested: date(t, "2027-01-05")}},
		Changes:      []shortage.EngineeringChange{{Number: "E1", Product: "P1", Material: "M9", Action: shortage.Added, Effective: date(t, "2027-01-01"), Approved: true}},
		Receipts:     []shortage.Receipt{{Number: "C1", Purchase: "U0", Material: "M1", Ordered: date(t, "2026-11-01"), Received: date(t, "2026-11-10"), Qty: shortage.Units(8)}},
	}, s)
	for _, q := range fake.queries {
		require.Equal(t, "FKey ASC", q.OrderString)
	}
}

func TestKingdeeAppliesTheConfiguredFilter(t *testing.T) {
	fake := newFake(t)
	fake.fields.Orders.Filter = "FDocumentStatus = 'C' OR FX = '1'"
	_, err := fake.source().Load(context.Background())
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(fake.queries[0].FilterString, "(FDocumentStatus = 'C' OR FX = '1') AND "), fake.queries[0].FilterString)
}

func TestKingdeeReadsManyOrdersInBatches(t *testing.T) {
	fake := newFake(t)
	fake.rows["orders"], fake.rows["requirements"] = nil, nil
	for i := range 230 {
		order := fmt.Sprintf("O%03d", i)
		fake.rows["orders"] = append(fake.rows["orders"], map[string]any{"number": order, "product": "P1", "qty": "1", "status": "2", "start": "2027-01-06" + day})
		fake.rows["requirements"] = append(fake.rows["requirements"], map[string]any{"number": "R" + order, "line": "1", "order": order, "material": "M1", "required": "1", "issued": "0", "needDate": "2027-01-06" + day})
	}
	s, err := fake.source().Load(context.Background())
	require.NoError(t, err)
	require.Len(t, s.Requirements, 230)
	require.Equal(t, 3, fake.count("requirements"))
	require.Equal(t, 1, fake.count("stocks"))
}

func TestKingdeeWithoutOpenOrdersReadsNothingElse(t *testing.T) {
	fake := newFake(t)
	fake.rows["orders"] = nil
	s, err := fake.source().Load(context.Background())
	require.NoError(t, err)
	require.Empty(t, s.Requirements)
	require.Len(t, fake.queries, 1)
}

func TestKingdeeRefusesDataItCannotRead(t *testing.T) {
	for name, one := range map[string]struct {
		section string
		field   string
		value   any
		says    string
	}{
		"unknown stock status": {"stocks", "status", "8", `"8"`},
		"unknown order status": {"orders", "status", "9", `"9"`},
		"empty status":         {"stocks", "status", nil, "即时库存"},
		"no quantity":          {"requirements", "required", nil, "生产用料清单"},
		"bad date":             {"purchases", "expected", "soon", "采购订单"},
		"no need date":         {"requirements", "needDate", nil, "需求日期"},
		"zero need date":       {"requirements", "needDate", "0001-01-01" + day, "需求日期"},
		"bad line":             {"purchases", "line", "x", "采购订单"},
		"unknown material":     {"materials", "code", "M8", "M1"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := newFake(t)
			row := 0
			if one.section == "materials" {
				row = 1
			}
			fake.rows[one.section][row][one.field] = one.value
			s, err := fake.source().Load(context.Background())
			require.ErrorContains(t, err, one.says)
			require.Nil(t, s)
		})
	}
}

// A row that comes twice would count its quantity twice.
func TestKingdeeRefusesRepeatedRows(t *testing.T) {
	fake := newFake(t)
	fake.rows["stocks"] = append(fake.rows["stocks"], fake.rows["stocks"][0])
	fake.rows["stocks"][0]["key"] = "7"
	_, err := fake.source().Load(context.Background())
	require.ErrorContains(t, err, "即时库存")
}

func TestKingdeeFailsAsAWhole(t *testing.T) {
	for _, s := range sections {
		fake := newFake(t)
		fake.fail[s.name] = transport.WithClass(transport.ClassRejected, errors.New("客户机密原文"))
		snapshot, err := fake.source().Load(context.Background())
		require.ErrorContains(t, err, s.title)
		require.NotContains(t, err.Error(), "客户机密原文")
		require.Nil(t, snapshot)
	}
}

func TestKingdeeReadsReceiptsOfOneYear(t *testing.T) {
	fake := newFake(t)
	_, err := fake.source().Load(context.Background())
	require.NoError(t, err)
	i := slices.IndexFunc(fake.queries, func(q kingdee.BillQuery) bool { return q.FormID == "T_receipts" })
	require.Contains(t, fake.queries[i].FilterString, "F_received >= '2026-01-04'")
}
