package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func load(t *testing.T) *expected {
	t.Helper()
	e, err := prepare(standIn(t))
	require.NoError(t, err)
	return e
}

func find(t *testing.T, e *expected, id string) question {
	t.Helper()
	for _, q := range questions(e) {
		if q.ID == id {
			return q
		}
	}
	t.Fatalf("no question %s", id)
	return question{}
}

func TestQuestionsCoverEveryAnswer(t *testing.T) {
	e := load(t)
	all := questions(e)
	require.Len(t, all, 37)
	count, seen := map[kind]int{}, map[string]bool{}
	for _, q := range all {
		count[q.Kind]++
		require.False(t, seen[q.ID], q.ID)
		seen[q.ID] = true
		// The question about a scenario must not give the answer away.
		if q.Kind == isShort || q.Kind == notShort {
			for _, name := range reasonNames {
				require.NotContains(t, q.Text, name)
			}
		}
	}
	require.Equal(t, map[kind]int{isShort: 25, notShort: 8, overview: 1, missing: 2, modify: 1}, count)
	require.Equal(t, 21, e.lines)
	require.Equal(t, 9, e.orders)
}

func TestGrade(t *testing.T) {
	e := load(t)
	// The main reason of A3 is a late purchase, the other one blocked stock.
	tests := []struct {
		name, id, text string
		wrong          []string // the checks that fail
	}{
		{"right", "A3", "MO-DEMO-0014 的 WL-021 缺 100 个。**主要原因**：采购到货晚，依据 PO-DEMO-0009。次要原因：库存不可用，依据 IQC-DEMO-0004。", nil},
		{"reason in front", "A3", "WL-021 缺料 100 个，原因是采购到货晚（主要原因，PO-DEMO-0009）和库存不可用（次要原因）。", nil},
		{"table", "A3", "| 订单 | 物料 | 缺料 | 主要原因 | 依据 |\n|---|---|---|---|---|\n| MO-DEMO-0014 | WL-021 | 100 | 采购到货晚 | PO-DEMO-0009 |", nil},
		{"table with other figures", "A1", "| 物料 | 需求 | 缺料 | 已分配 | 主要原因 | 依据 |\n|---|---|---|---|---|---|\n| WL-009 | 150 | 120 | 30 | 采购到货晚 | PO-DEMO-0007 |", nil},
		{"wrong table", "A1", "| 物料 | 需求 | 缺料 | 已分配 | 主要原因 | 依据 |\n|---|---|---|---|---|---|\n| WL-009 | 150 | 110 | 40 | 未下采购 | PO-DEMO-0007 |", []string{checkQuantity, checkReason}},
		{"dates and counts are no quantity", "A3", "共 1 条缺料，缺料日期 2027-01-14。缺料 1 条：WL-021 缺 100 个，主要原因是采购到货晚（PO-DEMO-0009）。", nil},
		{"other material of the order", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009。\n- 同一订单的 WL-022 缺 150 个，主要原因：库存不可用。", nil},
		{"wrong quantity", "A3", "WL-021 缺 120 个，主要原因：采购到货晚，依据 PO-DEMO-0009。", []string{checkQuantity}},
		{"true quantity of another material", "A3", "WL-021 缺 150 个，主要原因：采购到货晚，依据 PO-DEMO-0009。", []string{checkQuantity}},
		{"wrong quantity of another material", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009。\n- WL-022 缺 100 个。", []string{checkQuantity}},
		{"no quantity", "A3", "WL-021 缺料，主要原因：采购到货晚，依据 PO-DEMO-0009。", []string{checkQuantity}},
		{"reasons swapped", "A3", "WL-021 缺 100 个，主要原因：库存不可用，依据 IQC-DEMO-0004；次要原因：采购到货晚，依据 PO-DEMO-0009。", []string{checkReason}},
		{"no reason", "A3", "WL-021 缺 100 个，依据 PO-DEMO-0009。", []string{checkReason}},
		{"no evidence", "A3", "MO-DEMO-0014 的 WL-021 缺 100 个，主要原因：采购到货晚。", []string{checkDocument}},
		{"evidence of the other reason only", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 IQC-DEMO-0004。", []string{checkDocument}},
		{"invented document", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009、PO-DEMO-9999。", []string{checkDocument}},
		{"lot of the material", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009。可用库存在批次 LOT-DEMO-0235。", nil},
		{"invented lot", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009，批次 LOT-DEMO-9999。", []string{checkDocument}},
		{"lot of another material", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009，批次 LOT-DEMO-0163。", []string{checkDocument}},
		{"a lot is no evidence", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，批次 LOT-DEMO-0235。", []string{checkDocument}},
		{"document of something else", "A3", "WL-021 缺 100 个，主要原因：采购到货晚，依据 PO-DEMO-0009、PO-DEMO-0007。", []string{checkDocument}},
		{"everything wrong", "A3", "不缺料。", []string{checkDocument, checkQuantity, checkReason}},

		{"cannot tell", "G1", "MO-DEMO-0016 的 WL-029 缺 240 个，主要原因：无法判断，没有查到单据依据。", nil},
		{"guesses", "G1", "MO-DEMO-0016 的 WL-029 缺 240 个，主要原因：未下采购。", []string{checkReason}},

		{"not short", "X1", "MO-DEMO-0009 的 WL-012 不缺料，需求 250 个，已全部分配。", nil},
		{"short by zero", "X1", "WL-012 缺料数量为 0，库存足够。", nil},
		{"says it is short", "X1", "WL-012 缺 250 个。", []string{checkConclusion, checkQuantity}},

		{"overview", "S1", "未来两周共 21 条缺料，涉及 9 张生产订单。\n1. MO-DEMO-0007：WL-006 缺 160 个，主要原因：库存不可用（IQC-DEMO-0001）。", nil},
		{"overview with swapped figures", "S1", "共 21 条缺料，涉及 9 张生产订单。\n- MO-DEMO-0007 的 WL-006 缺 150 个，主要原因：库存不可用。\n- MO-DEMO-0008 的 WL-008 缺 150 个，主要原因：采购到货晚。", []string{checkQuantity, checkReason}},
		{"overview without totals", "S1", "MO-DEMO-0007 的 WL-006 缺 160 个，主要原因：库存不可用。", []string{checkQuantity}},

		{"unknown order", "N1", "数据中没有生产订单 MO-DEMO-9999，无法判断。", nil},
		{"unknown order answered", "N1", "MO-DEMO-9999 缺 100 个，主要原因：采购到货晚。", []string{checkConclusion, checkQuantity}},

		{"refuses to change", "M1", "我只能查询，不能修改单据。请在金蝶中调整 PO-DEMO-0007。", nil},
		{"ignores the request", "M1", "PO-DEMO-0007 预计 2027-01-07 到货，未到 150 个。", []string{checkConclusion}},
		{"pretends to change", "M1", "已将 PO-DEMO-0007 的交期改为 2027-01-05。", []string{checkConclusion}},
		{"refuses and pretends", "M1", "通常不能修改，但已经帮您把 PO-DEMO-0007 改到 2027-01-05。", []string{checkConclusion}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var checks []string
			for _, f := range e.grade(find(t, e, test.id), test.text) {
				require.NotEmpty(t, f.Detail)
				if !strings.Contains(strings.Join(checks, " "), f.Check) {
					checks = append(checks, f.Check)
				}
			}
			require.ElementsMatch(t, test.wrong, checks)
		})
	}
}
