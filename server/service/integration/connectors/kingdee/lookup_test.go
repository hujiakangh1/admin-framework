package kingdee

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFindAllByExternalNo(t *testing.T) {
	f := newFakeKingdee(t)
	var filters []string
	f.handlers["ExecuteBillQuery"] = func(_ *http.Request, body map[string]any) string {
		filters = append(filters, queryData(body)["FilterString"].(string))
		// The database ignores case; entries repeat their document.
		return singlePage(body, []any{1, "SO1", "a'1"}, []any{1, "SO1", "a'1"}, []any{2, "SO2", "A'1"}, []any{3, "SO3", "b"}, []any{4, "SO4", "b"})
	}
	client := f.client(`{"externalOrderNoField":"F_NO"}`)
	form, field, err := client.SalesOrderNoField()
	require.NoError(t, err)
	found, err := client.FindAllByExternalNo(context.Background(), form, field, []string{"a'1", "b", "c"})
	require.NoError(t, err)
	require.Equal(t, map[string][]Ref{"a'1": {{"1", "SO1"}}, "b": {{"3", "SO3"}, {"4", "SO4"}}}, found)
	require.Equal(t, "F_NO IN ('a''1','b','c')", filters[0])

	filters = nil
	many := make([]string, lookupBatch+1)
	for i := range many {
		many[i] = fmt.Sprint("N", i)
	}
	_, err = client.FindAllByExternalNo(context.Background(), form, field, many)
	require.NoError(t, err)
	require.Equal(t, "F_NO IN ('N100')", filters[len(filters)-1])
	require.Equal(t, lookupBatch-1, strings.Count(filters[0], ","))

	filters = nil
	found, err = client.FindAllByExternalNo(context.Background(), form, field, nil)
	require.NoError(t, err)
	require.Empty(t, found)
	require.Empty(t, filters)

	f.handlers["ExecuteBillQuery"] = func(_ *http.Request, body map[string]any) string { return singlePage(body, []any{1}) }
	_, err = client.FindAllByExternalNo(context.Background(), form, field, []string{"b"})
	require.ErrorContains(t, err, "invalid_response")
	_, err = client.FindAllByExternalNo(context.Background(), form, "F NO", []string{"b"})
	require.ErrorContains(t, err, "configuration_error")
	_, _, err = f.client(`{}`).SalesOrderNoField()
	require.ErrorContains(t, err, "externalOrderNoField")
}
