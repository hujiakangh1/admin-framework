package kingdee

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQueryAllPagesUntilShortPage(t *testing.T) {
	f := newFakeKingdee(t)
	var starts []float64
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "BD_STOCK", data["FormId"])
		require.Equal(t, float64(2), data["Limit"])
		start := data["StartRow"].(float64)
		starts = append(starts, start)
		if start < 4 {
			return rows([]any{"a"}, []any{"b"})
		}
		return rows([]any{"c"})
	}
	got, err := f.client("").queryAll(context.Background(), billQuery{FormID: "BD_STOCK", FieldKeys: "FNumber", Limit: 2}, "kingdee test")
	require.NoError(t, err)
	require.Equal(t, []float64{0, 2, 4}, starts)
	require.Len(t, got, 5)
}

func TestQueryAllParsesErrorArray(t *testing.T) {
	f := newFakeKingdee(t)
	long := strings.Repeat("字", 300)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return `[[{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":0,"Errors":[{"FieldName":"FX","Message":"` + long + `"}]}}}]]`
	}
	_, err := f.client("").queryAll(context.Background(), billQuery{FormID: "BD_STOCK", FieldKeys: "FNumber"}, "kingdee warehouse query")
	require.Error(t, err)
	prefix := "remote_error: kingdee warehouse query failed: "
	require.True(t, strings.HasPrefix(err.Error(), prefix), err.Error())
	require.LessOrEqual(t, len([]rune(strings.TrimPrefix(err.Error(), prefix))), 201)
	require.Contains(t, err.Error(), "字字字")
}

func TestQuoteEscapes(t *testing.T) {
	require.Equal(t, "'A''B'", quote("A'B"))
}
