package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// defaultQueryLimit is the most rows Kingdee's published API terms allow per
// query.
const defaultQueryLimit = 1000

// BillQuery describes one ExecuteBillQuery call. Limit is the page size, 0 for
// the default.
type BillQuery struct {
	FormID       string
	FieldKeys    string
	FilterString string
	OrderString  string
	Limit        int
}

// Query returns every matching row. It requires an order, because rows of an
// unordered query can repeat or go missing between pages.
func (c *HTTPClient) Query(ctx context.Context, q BillQuery) ([][]any, error) {
	if strings.TrimSpace(q.FormID) == "" || strings.TrimSpace(q.OrderString) == "" {
		return nil, invalidRequest("kingdee query needs a form and an order")
	}
	return c.queryAll(ctx, q, "kingdee "+q.FormID+" query")
}

// CellString returns a query cell as trimmed text, "" when it is missing.
func CellString(row []any, i int) string { return cellString(row, i) }

// Quote makes a FilterString string literal.
func Quote(s string) string { return quote(s) }

// queryAll runs ExecuteBillQuery page by page until an empty page. A short page
// is not the end: the server may return fewer rows than Limit, so the next page
// starts after the rows actually received.
func (c *HTTPClient) queryAll(ctx context.Context, q BillQuery, operation string) ([][]any, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	var all [][]any
	for {
		page, err := c.queryPage(ctx, q, len(all), limit, operation)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return all, nil
		}
		all = append(all, page...)
	}
}

func (c *HTTPClient) queryPage(ctx context.Context, q BillQuery, start, limit int, operation string) ([][]any, error) {
	payload := map[string]any{"data": map[string]any{
		"FormId":       q.FormID,
		"FieldKeys":    q.FieldKeys,
		"FilterString": q.FilterString,
		"OrderString":  q.OrderString,
		"TopRowCount":  0,
		"StartRow":     start,
		"Limit":        limit,
	}}
	data, err := c.invoke(ctx, queryService, operation, payload)
	if err != nil {
		return nil, err
	}
	if status, ok := statusOf(data); ok && !status.IsSuccess {
		return nil, rejection(status, operation, false)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var rows [][]any
	if err := decoder.Decode(&rows); err != nil {
		return nil, transport.WithClass(lostReply(false), fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
	}
	return rows, nil
}

func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func modifiedAfter(t *time.Time) string {
	if t == nil {
		return ""
	}
	return " AND FModifyDate > '" + t.In(transport.ChinaTime).Format(transport.TimeLayout) + "'"
}

func cell(row []any, i int) any {
	if i < len(row) {
		return row[i]
	}
	return nil
}

func cellString(row []any, i int) string {
	switch v := cell(row, i).(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

func cellFloat(row []any, i int) float64 {
	switch v := cell(row, i).(type) {
	case json.Number:
		f, _ := v.Float64()
		return f
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f
	default:
		return 0
	}
}

func parseKingdeeTime(s string) (time.Time, error) {
	return transport.ParseChinaTime(s)
}
