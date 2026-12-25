package kingdee

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// maxOperationNumbers is the most documents one write call may carry.
const maxOperationNumbers = 100

const documentStatusField = "FDocumentStatus"

// Values of FDocumentStatus.
const (
	statusCreated  = "A"
	statusInReview = "B"
	statusAudited  = "C"
	statusReopened = "D"
)

// Submit sends documents for review. Like Audit and UnAudit it succeeds when
// the documents already are in the wanted status, so it is safe to repeat.
func (c *HTTPClient) Submit(ctx context.Context, form Form, numbers []string) error {
	return c.operate(ctx, "Submit", form, numbers, statusInReview, statusAudited)
}

func (c *HTTPClient) Audit(ctx context.Context, form Form, numbers []string) error {
	return c.operate(ctx, "Audit", form, numbers, statusAudited)
}

func (c *HTTPClient) UnAudit(ctx context.Context, form Form, numbers []string) error {
	return c.operate(ctx, "UnAudit", form, numbers, statusCreated, statusReopened)
}

// Statuses returns the FDocumentStatus values of each number. A base data
// number can exist in several organizations, hence the list.
func (c *HTTPClient) Statuses(ctx context.Context, form Form, numbers []string) (map[string][]string, error) {
	form, numbers, err := operationTarget(form, numbers)
	if err != nil {
		return nil, err
	}
	quoted := make([]string, len(numbers))
	for i, number := range numbers {
		quoted[i] = quote(number)
	}
	rows, err := c.queryAll(ctx, BillQuery{
		FormID:       form.ID,
		FieldKeys:    form.NumberField + "," + documentStatusField,
		FilterString: form.NumberField + " IN (" + strings.Join(quoted, ",") + ")",
		OrderString:  form.KeyField + " ASC",
	}, "kingdee "+form.ID+" status query")
	if err != nil {
		return nil, err
	}
	statuses := map[string][]string{}
	for _, row := range rows {
		number := cellString(row, 0)
		statuses[number] = append(statuses[number], cellString(row, 1))
	}
	return statuses, nil
}

func operationTarget(form Form, numbers []string) (Form, []string, error) {
	form, err := form.normalize()
	if err != nil {
		return form, nil, err
	}
	var unique []string
	for _, number := range numbers {
		number = strings.TrimSpace(number)
		if number == "" {
			return form, nil, invalidRequest("kingdee %s document number is empty", form.ID)
		}
		if !slices.Contains(unique, number) {
			unique = append(unique, number)
		}
	}
	if len(unique) == 0 || len(unique) > maxOperationNumbers {
		return form, nil, invalidRequest("kingdee %s needs 1 to %d document numbers", form.ID, maxOperationNumbers)
	}
	return form, unique, nil
}

// operate runs one status change. A refused or unanswered call still counts as
// done when every document already has one of the wanted statuses.
func (c *HTTPClient) operate(ctx context.Context, service string, form Form, numbers []string, wanted ...string) error {
	form, numbers, err := operationTarget(form, numbers)
	if err != nil {
		return err
	}
	operation := "kingdee " + form.ID + " " + strings.ToLower(service)
	err = c.sendOperation(ctx, service, operation, form.ID, numbers)
	if class := transport.ClassOf(err); class != transport.ClassRejected && class != transport.ClassUnknown {
		return err
	}
	statuses, queryErr := c.Statuses(ctx, form, numbers)
	if queryErr != nil {
		return err
	}
	for _, number := range numbers {
		if len(statuses[number]) == 0 {
			return err
		}
		for _, status := range statuses[number] {
			if !slices.Contains(wanted, status) {
				return err
			}
		}
	}
	return nil
}

func (c *HTTPClient) sendOperation(ctx context.Context, service, operation, formID string, numbers []string) error {
	reply, err := c.invoke(ctx, service, operation, map[string]any{"formid": formID, "data": map[string]any{"Numbers": numbers}})
	if err != nil {
		return err
	}
	status, ok := statusOf(reply)
	if !ok {
		return transport.WithClass(transport.ClassUnknown, fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
	}
	if !status.IsSuccess {
		return rejection(status, operation, true)
	}
	return nil
}
