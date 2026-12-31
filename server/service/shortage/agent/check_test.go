package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func demoFacts(t *testing.T) *facts {
	t.Helper()
	var result any
	require.NoError(t, json.Unmarshal([]byte(`{"baseDate":"2027-01-04","total":21,"lines":[
		{"order":"MO-DEMO-0008","material":"WL-009","materialName":"5寸刀头","needDate":"2027-01-06","short":1200,"demand":0.5,
		 "reasons":[{"advice":"催采购订单 PO-DEMO-0007 提前 3 天，不晚于 2027-01-06 到货。","evidence":[{"number":"PO-DEMO-0007","date":"2027-01-17"},{"number":"100234"}]}]}]}`), &result))
	return factsOf([]any{result})
}

func TestCheckAccepts(t *testing.T) {
	for _, text := range []string{
		"MO-DEMO-0008 缺 WL-009，依据 PO-DEMO-0007。",
		"mo-demo-0008/PO-DEMO-0007：1200 个，1,200 个，1200.0 个，0.5 个",
		"MO‑DEMO‑0008 缺 1200个", // non-breaking hyphens
		"MO-DEMO-0008 需求日期 2027-01-06、2027年1月6日、1月6日、1 月 6 日、01-06、1/6",
		"MO-DEMO-0008：1月6日至17日，2027-01-04~2027-01-17",
		"1. MO-DEMO-0008\n2、PO-DEMO-0007\n**3. WL-009**\n（4）100234",
		"| MO-DEMO-0008 | WL-009 | 1200 |",
		"未来 14 天内 MO-DEMO-0008 缺料", // from the question
		"MO-DEMO-0008 的 5寸刀头缺 1200pcs",
		"MO-DEMO-0008 有两个原因，另一个是到货晚三天",
		"MO-DEMO-0008，共二十一条",
	} {
		require.Empty(t, check(text, "未来14天会缺料吗", demoFacts(t)), text)
	}
}

func TestCheckRefuses(t *testing.T) {
	for text, says := range map[string]string{
		"MO-DEMO-0008 等 PO-DEMO-0099":       "PO-DEMO-0099",
		"MO-DEMO-0008 等 PO-0007":            "PO-0007",
		"PO-DEMO-0007、0008":                 "0008",
		"MO-DEMO-00081 缺料":                  "MO-DEMO-00081",
		"MO-DEMO-0008-2 缺料":                 "MO-DEMO-0008-2",
		"MO-DEMO-0008 缺 1201 个":             "1201",
		"MO-DEMO-0008 缺 8 个":                "8", // not a quantity just because a number ends in it
		"MO-DEMO-0008 缺 1200pcs、1300pcs":    "1300",
		"MO-DEMO-0008 需求日期 2027-01-07":      "2027-01-07",
		"MO-DEMO-0008 需求日期 1月7日":            "1月7日",
		"MO-DEMO-0008 需求日期 2028年1月6日":       "2028",
		"MO-DEMO-0008 占 21%":                "21%",
		"MO-DEMO-0008 缺 0.5万":               "0.5万",
		"MO-DEMO-0008，共三十五条":                "三十五条",
		"共 21 条缺料。":                         "单据号",
		"MO-DEMO-0008 涉及 WL-0O9 和 ECN-1":    "ECN-1",
		"MO-DEMO-0008 缺 1200 个，合计 2,400 个。": "2,400",
	} {
		problems := check(text, "未来14天会缺料吗", demoFacts(t))
		require.NotEmpty(t, problems, text)
		require.Contains(t, strings.Join(problems, " "), says, text)
	}
}

func TestCheckWithoutResults(t *testing.T) {
	require.Empty(t, check("你好，我可以查询缺料情况。", "你好", factsOf(nil)))
	for _, text := range []string{"不缺料", "库存足够", "MO-DEMO-0008 会缺料", "MO-DEMO-0008"} {
		require.NotEmpty(t, check(text, "MO-DEMO-0008 缺料吗", factsOf(nil)), text)
	}
}

func TestNumbersOfTheQuestionAndThePeriodAreKnown(t *testing.T) {
	view := demoView(t)
	result, err := Use(view, ShortagesTool, json.RawMessage(`{"days":14}`))
	require.NoError(t, err)
	f := factsOf([]any{result})
	for _, text := range []string{"未来 14 天", "未来 2 周", "未来两周", "2027-01-04 到 2027-01-17", "**21** 条", "| 21 | 9 |"} {
		require.Empty(t, check(text+" MO-DEMO-0008", "未来两周哪些订单缺料", f), text)
	}
}

// What the code words itself has to pass, or the check refuses true answers.
func TestDescriptionsPassTheCheck(t *testing.T) {
	view := demoView(t)
	var queries [][2]string
	for _, m := range view.Snapshot.Materials {
		for _, tool := range []string{ShortagesTool, SupplyTool, ChangesTool, HistoryTool} {
			queries = append(queries, [2]string{tool, encode(map[string]string{"material": m.Code})})
		}
	}
	for _, o := range view.Snapshot.Orders {
		queries = append(queries, [2]string{ShortagesTool, encode(map[string]string{"order": o.Number})})
	}
	queries = append(queries, [2]string{ShortagesTool, `{}`}, [2]string{ShortagesTool, `{"days":14}`}, [2]string{ShortagesTool, `{"from":"2027-01-10"}`})
	for _, q := range queries {
		result, err := Use(view, q[0], json.RawMessage(q[1]))
		require.NoError(t, err, q)
		text := describe(result)
		require.NotEmpty(t, text, q)
		require.Empty(t, check(text, "", factsOf([]any{result})), "%s: %s", q, text)
	}
}
