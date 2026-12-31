package shortage

import (
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

func TestAdvice(t *testing.T) {
	start, err := model.ParseDate("2027-01-04")
	require.NoError(t, err)
	at := func(f fixture) fixture { // move the fixture to dates that can be read
		days := int(start - base)
		f.BaseDate = start
		for i := range f.Orders {
			f.Requirements[i].NeedDate = f.Requirements[i].NeedDate.AddDays(days)
		}
		for i := range f.Purchases {
			f.Purchases[i].Ordered = f.Purchases[i].Ordered.AddDays(days)
			f.Purchases[i].Expected = f.Purchases[i].Expected.AddDays(days)
		}
		for i := range f.Changes {
			f.Changes[i].Effective = f.Changes[i].Effective.AddDays(days)
		}
		return f
	}
	short := func() fixture { return newFixture().need("O1", 3, 10) }
	for name, one := range map[string]struct {
		data fixture
		want string
	}{
		"change": {short().added("EC1", 0), "确认工程变更 EC1 的切换日期，为新增物料 M 备货 10 个。"},
		// What is already on its way must not be ordered again.
		"change, on its way":  {short().added("EC1", 0).purchase("PO1", 5, 10), "确认工程变更 EC1 的切换日期，能否推迟到新增物料 M 可用之后。"},
		"change, partly":      {short().added("EC1", 0).purchase("PO1", 5, 2).plan("PL1", 5, 0), "确认工程变更 EC1 的切换日期，为新增物料 M 备货 3 个。"},
		"inspection, freeze":  {short().stock("A", 4, model.Inspecting, "Q1").stock("B", 9, model.Frozen, "Z1"), "催检验单 Q1（4 个）、处理冻结单 Z1（6 个）。"},
		"stock, no document":  {short().stock("A", 4, model.Inspecting, "").stock("", 9, model.Frozen, ""), "处理仓库 W 的冻结库存（9 个，无单据号）、催检仓库 W 批号 A 的待检库存（1 个，无单据号）。"},
		"late":                {short().purchase("PO1", 5, 4).purchase("PO2", 6, 9), "催采购订单 PO1 提前 2 天、PO2 提前 3 天，不晚于 2027-01-07 到货。"},
		"late, past its date": {short().purchase("PO1", -2, 10), "采购订单 PO1 已过预计到货日 2 天，向供应商确认到货日期。"},
		"late, both":          {short().purchase("PO1", -2, 4).purchase("PO2", 6, 9), "采购订单 PO1 已过预计到货日 2 天，向供应商确认到货日期。催采购订单 PO2 提前 3 天，不晚于 2027-01-07 到货。"},
		// It cannot arrive before a day that is over.
		"late, need is past": {newFixture().need("O1", -1, 10).purchase("PO1", 5, 10), "需求日期已过，催采购订单 PO1（预计 2027-01-09）尽快到货。"},
		"plan":               {short().plan("PL1", 10, 4), "把计划订单 PL1 剩余的 6 个转成采购订单。"},
		"taken":              {short().need("O0", 2, 7).usable(10), "与生产订单 O0（已占用 7 个）协调先后，调整会影响对方。"},
		"lead time":          {short().received(11, 12, 13), "复核物料 M 的提前期：设定 10 天，最近 3 次实际 11、12、13 天。"},
		"unknown":            {short(), "没有找到依据，需要人工核对。已查过库存、采购、计划订单、工程变更和到货记录。"},
		"given to others":    {short().need("O2", 8, 10).purchase("PO1", 5, 10), "催采购订单 PO1 提前 2 天，不晚于 2027-01-07 到货。这些数量已用于其他订单，不能补上这个缺口。"},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, one.want, lineOf(t, at(one.data).calculate(t), "O1").Reasons[0].Advice)
		})
	}
}
