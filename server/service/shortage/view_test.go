package shortage

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/stretchr/testify/require"
)

func demoView(t *testing.T) *View {
	t.Helper()
	start, err := model.ParseDate("2027-01-04")
	require.NoError(t, err)
	snapshot, err := source.NewMock(start, time.Now).Load(context.Background())
	require.NoError(t, err)
	return NewView(snapshot, "mock", time.Now())
}

func list(t *testing.T, v *View, q ListQuery) List {
	t.Helper()
	found, err := v.List(q)
	require.NoError(t, err)
	require.NotNil(t, found.Lines)
	return found
}

func TestListTwoWeeks(t *testing.T) {
	found := list(t, demoView(t), ListQuery{Days: 14})
	require.Equal(t, 21, found.Total)
	require.Len(t, found.Lines, 21)
	require.False(t, found.Truncated)
	require.Equal(t, []string{"2027-01-04", "2027-01-04", "2027-01-17"}, []string{found.BaseDate.String(), found.From.String(), found.To.String()})
	require.Equal(t, 9, found.Summary.Orders)
	require.Equal(t, 1, found.Overdue)
	require.Equal(t, OrderCount{Order: "MO-DEMO-0007", NeedDate: found.BaseDate - 2, Lines: 1}, found.ByOrder[0])
	require.Equal(t, OrderCount{Order: "MO-DEMO-0008", NeedDate: found.BaseDate + 2, Lines: 3}, found.ByOrder[1])
	require.Len(t, found.ByOrder, 9)
	require.Equal(t, ReasonCount{Code: model.EngineeringChanged, Name: "工程变更", Lines: 3}, found.ByReason[0]) // by main reason
	total := 0
	for _, r := range found.ByReason {
		total += r.Lines
	}
	require.Equal(t, 21, total)
	require.Empty(t, found.Lines[0].Allocations) // only in the detail
	require.Equal(t, "库存不可用", found.Lines[0].Reasons[0].Name)
}

func TestListPages(t *testing.T) {
	v := demoView(t)
	require.Len(t, list(t, v, ListQuery{}).Lines, 25)
	page := list(t, v, ListQuery{Page: 3, PageSize: 10})
	require.Len(t, page.Lines, 5)
	require.Equal(t, 25, page.Total)
	require.Empty(t, list(t, v, ListQuery{Page: 4, PageSize: 10}).Lines)
	require.Len(t, list(t, v, ListQuery{PageSize: 1000}).Lines, 25)
}

func TestSummaryIgnoresTheReason(t *testing.T) {
	v := demoView(t)
	all, one := list(t, v, ListQuery{Days: 14}), list(t, v, ListQuery{Days: 14, Reason: "lead_time"})
	require.Equal(t, all.Summary, one.Summary)
	require.Equal(t, all.ByReason, one.ByReason)
	require.Equal(t, 2, one.Total) // WL-020 mainly, WL-014 also
}

func TestListTellsWhyNothingIsShort(t *testing.T) {
	v := demoView(t)
	for name, one := range map[string]struct {
		query ListQuery
		says  []string
	}{
		"unknown order":    {ListQuery{Order: "MO-DEMO-9999"}, []string{"没有生产订单 MO-DEMO-9999"}},
		"ended order":      {ListQuery{Order: "MO-DEMO-0004"}, []string{"MO-DEMO-0004", "已结案", "不缺料"}},
		"ended, material":  {ListQuery{Order: "MO-DEMO-0004", Material: "WL-037"}, []string{"已结案"}},
		"not in the list":  {ListQuery{Order: "MO-DEMO-0012", Material: "WL-038"}, []string{"用料清单", "没有物料 WL-038", "不缺料"}},
		"all issued":       {ListQuery{Order: "MO-DEMO-0007", Material: "WL-007"}, []string{"应发 200", "已领 200"}},
		"over-issued":      {ListQuery{Order: "MO-DEMO-0012", Material: "WL-036"}, []string{"应发 400", "已领 430"}},
		"enough":           {ListQuery{Order: "MO-DEMO-0015", Material: "WL-035"}, []string{"MO-DEMO-0015", "需要 80", "已分配 80", "不缺料"}},
		"order not short":  {ListQuery{Order: "MO-DEMO-0012"}, []string{"MO-DEMO-0012", "不缺料"}},
		"material enough":  {ListQuery{Material: "WL-012"}, []string{"WL-012", "没有缺料"}},
		"outside the days": {ListQuery{Order: "MO-DEMO-0019", Days: 14}, []string{"MO-DEMO-0019", "2027-01-22", "不在查询的日期内"}},
		"nothing at all":   {ListQuery{From: "2028-01-01"}, []string{"没有缺料"}},
	} {
		t.Run(name, func(t *testing.T) {
			found := list(t, v, one.query)
			require.Zero(t, found.Total)
			for _, text := range one.says {
				require.Contains(t, found.Note, text)
			}
		})
	}
	require.Empty(t, list(t, v, ListQuery{Order: "MO-DEMO-0008"}).Note)
}

func TestMaterialsAreFoundByName(t *testing.T) {
	v := demoView(t)
	require.Equal(t, 1, list(t, v, ListQuery{Material: "风扇电机"}).Total)
	require.Equal(t, 1, list(t, v, ListQuery{Material: "wl-006"}).Total)
	require.Equal(t, 1, list(t, v, ListQuery{Material: " 遥控 "}).Total) // part of a name

	_, err := v.List(ListQuery{Material: "水箱"}) // the name of one, part of another
	require.NoError(t, err)
	_, err = v.List(ListQuery{Material: "电机"})
	require.ErrorAs(t, err, new(Invalid))
	require.ErrorContains(t, err, "WL-006 风扇电机")
	require.ErrorContains(t, err, "WL-024 吸尘电机")
	_, err = v.Supply(MaterialQuery{Material: "WL-999"})
	require.ErrorContains(t, err, "没有物料 WL-999")
	_, err = v.Supply(MaterialQuery{})
	require.ErrorAs(t, err, new(Invalid))
}

func TestListRefusesBadQueries(t *testing.T) {
	v := demoView(t)
	for _, q := range []ListQuery{
		{Days: -1}, {Days: 366}, {Days: 14, From: "2027-01-04"}, {From: "soon"}, {To: "2027-02-30"},
		{From: "2027-01-05", To: "2027-01-04"}, {Reason: "weather"}, {Page: -1},
	} {
		_, err := v.List(q)
		require.ErrorAs(t, err, new(Invalid), "%+v", q)
	}
}

func TestDetail(t *testing.T) {
	v := demoView(t)
	found, err := v.Detail(DetailQuery{Order: "MO-DEMO-0009", List: "PB-DEMO-0009", Line: 6})
	require.NoError(t, err)
	require.Equal(t, "WL-011", found.Material)
	require.Len(t, found.Allocations, 2)
	require.Equal(t, model.Units(90), found.Short)
	_, err = v.Detail(DetailQuery{Order: "MO-DEMO-0009", List: "PB-DEMO-0009", Line: 99})
	require.ErrorAs(t, err, new(Invalid))
}

func TestSupply(t *testing.T) {
	found, err := demoView(t).Supply(MaterialQuery{Material: "WL-021"})
	require.NoError(t, err)
	require.Equal(t, "蓝牙主板", found.Material.Name)
	require.Equal(t, []model.Qty{0, model.Units(5), 0, model.Units(100), 0},
		[]model.Qty{found.Usable, found.Inspecting, found.Frozen, found.OnOrder, found.NotConverted})
	require.Len(t, found.Stocks, 1)
	require.Equal(t, []string{"PO-DEMO-0009", "PO-DEMO-0012"}, []string{found.Purchases[0].Number, found.Purchases[1].Number}) // first expected first
	require.NotNil(t, found.Plans)
	require.Len(t, found.Demands, 1)
	require.Equal(t, model.Units(100), found.Demands[0].Short)
}

func TestSupplyLeavesOutWhatWillNotArrive(t *testing.T) {
	v := demoView(t)
	found, err := v.Supply(MaterialQuery{Material: "WL-024"}) // its purchase is closed
	require.NoError(t, err)
	require.Zero(t, found.OnOrder)
	require.Equal(t, model.PurchaseClosed, found.Purchases[0].Status)
	found, err = v.Supply(MaterialQuery{Material: "WL-023"}) // its plan is to make it
	require.NoError(t, err)
	require.Zero(t, found.NotConverted)
	require.Len(t, found.Plans, 1)
}

func TestChanges(t *testing.T) {
	v := demoView(t)
	for want, q := range map[int]ChangeQuery{
		2: {Number: "ECN-DEMO-0003"}, 1: {Material: "红外接收头"}, 0: {Material: "WL-001"},
	} {
		found, err := v.Changes(q)
		require.NoError(t, err)
		require.Len(t, found.Changes, want)
		require.Equal(t, want == 0, found.Note != "")
	}
	found, err := v.Changes(ChangeQuery{Product: "CP-012"})
	require.NoError(t, err)
	require.False(t, found.Changes[0].InForce) // effective in 20 days
	require.Equal(t, []string{"桌面充电座", "硅胶防滑垫"}, []string{found.Changes[0].ProductName, found.Changes[0].MaterialName})
	_, err = v.Changes(ChangeQuery{})
	require.ErrorAs(t, err, new(Invalid))
}

func TestHistory(t *testing.T) {
	v := demoView(t)
	found, err := v.History(MaterialQuery{Material: "WL-014"})
	require.NoError(t, err)
	require.Equal(t, 15, found.Material.LeadDays)
	require.True(t, found.TooSlow)
	require.Len(t, found.Receipts, 4)
	require.Equal(t, []any{"RC-DEMO-0144", 20, 5}, []any{found.Receipts[0].Number, found.Receipts[0].Days, found.Receipts[0].Over}) // latest first
	require.Contains(t, found.Conclusion, "最近 3 次")

	found, err = v.History(MaterialQuery{Material: "WL-026"})
	require.NoError(t, err)
	require.False(t, found.TooSlow)
	require.Contains(t, found.Conclusion, "不足 3 次")
}

func TestViewsAreJSONWithoutEmptyEvidenceFields(t *testing.T) {
	raw, err := json.Marshal(list(t, demoView(t), ListQuery{Order: "MO-DEMO-0008", Material: "WL-010"}).Lines[0].Reasons)
	require.NoError(t, err)
	require.JSONEq(t, `[{"code":"engineering_change","name":"工程变更","primary":true,"covers":150,
		"evidence":[{"kind":"change","number":"ECN-DEMO-0002","date":"2026-12-30"}],
		"advice":"确认工程变更 ECN-DEMO-0002 的切换日期，为新增物料 WL-010 备货 150 个。"}]`, string(raw))
}

func TestNumbersAreFoundWhateverTheirCase(t *testing.T) {
	data := newFixture().need("Mo1a", 3, 10).added("Ec1a", 0)
	require.NoError(t, data.Validate())
	v := NewView(data.Snapshot, "mock", time.Now())
	require.Equal(t, 1, list(t, v, ListQuery{Order: " mO1A "}).Total)
	found, err := v.Changes(ChangeQuery{Number: "eC1A"})
	require.NoError(t, err)
	require.Len(t, found.Changes, 1)
}

func TestListByProduct(t *testing.T) {
	v := demoView(t)
	require.Equal(t, 2, list(t, v, ListQuery{Material: "CP-010"}).Total)
	require.Contains(t, list(t, v, ListQuery{Material: "CP-012"}).Note, "CP-012 桌面充电座")
}
