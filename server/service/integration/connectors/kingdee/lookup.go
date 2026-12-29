package kingdee

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// lookupBatch keeps the filter of one query short.
const lookupBatch = 100

// SalesOrderNoField returns the sales order form and its field for the
// Lingxing order number.
func (c *HTTPClient) SalesOrderNoField() (Form, string, error) {
	options, err := c.salesOrderOptions()
	return Form{ID: salesOrderForm}, options.ExternalOrderNoField, err
}

// FindAllByExternalNo returns every document with one of these external
// numbers, by number. Unlike FindByExternalNo it does not mind several with the
// same one.
func (c *HTTPClient) FindAllByExternalNo(ctx context.Context, form Form, field string, values []string) (map[string][]Ref, error) {
	form, err := form.normalize()
	if err != nil {
		return nil, err
	}
	if !transport.ValidFieldKey(field) {
		return nil, invalidRequest("kingdee %s needs a valid field for the external number", form.ID)
	}
	found := map[string][]Ref{}
	for batch := range slices.Chunk(values, lookupBatch) {
		literals := make([]string, len(batch))
		wanted := make(map[string]bool, len(batch))
		for i, value := range batch {
			literals[i], wanted[value] = quote(value), true
		}
		rows, err := c.queryAll(ctx, BillQuery{
			FormID: form.ID, FieldKeys: form.KeyField + "," + form.NumberField + "," + field,
			FilterString: field + " IN (" + strings.Join(literals, ",") + ")", OrderString: form.KeyField + " ASC",
		}, "kingdee "+form.ID+" lookup")
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if len(row) != 3 {
				return nil, transport.WithClass(transport.ClassTransient, fmt.Errorf("invalid_response: kingdee %s lookup returned an unexpected response", form.ID))
			}
			// The database usually ignores case, so near matches come along.
			value, ref := rawString(row, 2), Ref{ID: cellString(row, 0), Number: cellString(row, 1)}
			if wanted[value] && !slices.Contains(found[value], ref) {
				found[value] = append(found[value], ref)
			}
		}
	}
	return found, nil
}
