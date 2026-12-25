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

type billQuery struct {
	FormID       string
	FieldKeys    string
	FilterString string
	OrderString  string
	Limit        int
}

// queryAll runs ExecuteBillQuery page by page until an empty page. A short page
// is not the end: the server may return fewer rows than Limit, so the next page
// starts after the rows actually received.
func (c *HTTPClient) queryAll(ctx context.Context, q billQuery, operation string) ([][]any, error) {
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

func (c *HTTPClient) queryPage(ctx context.Context, q billQuery, start, limit int, operation string) ([][]any, error) {
	payload := map[string]any{"data": map[string]any{
		"FormId":       q.FormID,
		"FieldKeys":    q.FieldKeys,
		"FilterString": q.FilterString,
		"OrderString":  q.OrderString,
		"TopRowCount":  0,
		"StartRow":     start,
		"Limit":        limit,
	}}
	data, err := c.invoke(ctx, "ExecuteBillQuery", operation, payload)
	if err != nil {
		return nil, err
	}
	if status, ok := statusOf(data); ok && !status.IsSuccess {
		return nil, fmt.Errorf("remote_error: %s failed: %s", operation, remoteMessages(status))
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var rows [][]any
	if err := decoder.Decode(&rows); err != nil {
		return nil, fmt.Errorf("invalid_response: %s returned an unexpected response", operation)
	}
	return rows, nil
}

// quote makes a FilterString string literal.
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
