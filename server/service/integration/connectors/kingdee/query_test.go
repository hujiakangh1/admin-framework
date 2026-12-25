package kingdee

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

// cappedQuery serves total numbered rows, never more than serverMax per call,
// and records the StartRow of every call.
func cappedQuery(total, serverMax int, starts *[]int) func(*http.Request, map[string]any) string {
	return func(_ *http.Request, body map[string]any) string {
		data := queryData(body)
		start, limit := int(data["StartRow"].(float64)), int(data["Limit"].(float64))
		*starts = append(*starts, start)
		page := [][]any{}
		for i := start; i < total && len(page) < min(limit, serverMax); i++ {
			page = append(page, []any{i})
		}
		return rows(page...)
	}
}

func requireNumberedRows(t *testing.T, got [][]any, total int) {
	t.Helper()
	require.Len(t, got, total)
	for i, row := range got {
		require.Equal(t, strconv.Itoa(i), cellString(row, 0))
	}
}

func TestQueryAllDefaultPageFitsKingdeeLimit(t *testing.T) {
	f := newFakeKingdee(t)
	var limits []float64
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		limits = append(limits, queryData(body)["Limit"].(float64))
		return `[]`
	}
	_, err := f.client("").queryAll(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber"}, "kingdee test")
	require.NoError(t, err)
	require.Equal(t, []float64{1000}, limits)
}

func TestQueryAllReturnsEveryRowWhenServerCapsPages(t *testing.T) {
	f := newFakeKingdee(t)
	var starts []int
	f.handlers["ExecuteBillQuery"] = cappedQuery(1200, 500, &starts)
	got, err := f.client("").queryAll(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber"}, "kingdee test")
	require.NoError(t, err)
	requireNumberedRows(t, got, 1200)
	require.Equal(t, []int{0, 500, 1000, 1200}, starts)
}

func TestQueryAllStopsAfterExactlyFullPages(t *testing.T) {
	f := newFakeKingdee(t)
	var starts []int
	f.handlers["ExecuteBillQuery"] = cappedQuery(4, 1000, &starts)
	got, err := f.client("").queryAll(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber", Limit: 2}, "kingdee test")
	require.NoError(t, err)
	requireNumberedRows(t, got, 4)
	require.Equal(t, []int{0, 2, 4}, starts)
}

func TestQueryAllParsesErrorArray(t *testing.T) {
	f := newFakeKingdee(t)
	long := strings.Repeat("字", 300)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return `[[{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":0,"Errors":[{"FieldName":"FX","Message":"` + long + `"}]}}}]]`
	}
	_, err := f.client("").queryAll(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber"}, "kingdee warehouse query")
	require.Error(t, err)
	prefix := "remote_error: kingdee warehouse query failed: "
	require.True(t, strings.HasPrefix(err.Error(), prefix), err.Error())
	require.LessOrEqual(t, len([]rune(strings.TrimPrefix(err.Error(), prefix))), 201)
	require.Contains(t, err.Error(), "字字字")
}

func TestQuoteEscapes(t *testing.T) {
	require.Equal(t, "'A''B'", quote("A'B"))
}

func TestQueryRequiresOrder(t *testing.T) {
	f := newFakeKingdee(t)
	_, err := f.client("").Query(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber"})
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	require.Zero(t, f.logins.Load())
}

func TestQueryReturnsEveryPage(t *testing.T) {
	f := newFakeKingdee(t)
	var starts []int
	f.handlers["ExecuteBillQuery"] = cappedQuery(5, 2, &starts)
	got, err := f.client("").Query(context.Background(), BillQuery{FormID: "BD_STOCK", FieldKeys: "FNumber", OrderString: "FNumber ASC"})
	require.NoError(t, err)
	requireNumberedRows(t, got, 5)
	require.Equal(t, "4", CellString(got[4], 0))
}
