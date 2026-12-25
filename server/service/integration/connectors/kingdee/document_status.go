package kingdee

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// maxOperationNumbers is the most documents one write call may carry.
const maxOperationNumbers = 100

const (
	documentStatusField = "FDocumentStatus"
	forbidStatusField   = "FForbidStatus"
)

// Values of FDocumentStatus.
const (
	statusCreated  = "A"
	statusInReview = "B"
	statusAudited  = "C"
	statusReopened = "D"
)

// Values of FForbidStatus.
const (
	statusEnabled   = "A"
	statusForbidden = "B"
)

// Codes of the operations that only ExecuteOperation offers.
const (
	forbidOperation = "Forbid"
	enableOperation = "Enable"
)

// validID leaves out "0", which Kingdee uses for "none", and the comma, which
// separates IDs in a request.
var validID = regexp.MustCompile(`^(?:[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)$`)

// Submit sends documents for review. Like the other operations it succeeds when
// the documents already are in the wanted status, so it is safe to repeat.
func (c *HTTPClient) Submit(ctx context.Context, form Form, numbers []string) error {
	return c.operateNumbers(ctx, "Submit", form, numbers, statusInReview, statusAudited)
}

func (c *HTTPClient) Audit(ctx context.Context, form Form, numbers []string) error {
	return c.operateNumbers(ctx, "Audit", form, numbers, statusAudited)
}

func (c *HTTPClient) UnAudit(ctx context.Context, form Form, numbers []string) error {
	return c.operateNumbers(ctx, "UnAudit", form, numbers, statusCreated, statusReopened)
}

// SubmitIDs is Submit by internal ID. A base data number can exist in several
// organizations, so base data should be changed by ID.
func (c *HTTPClient) SubmitIDs(ctx context.Context, form Form, ids []string) error {
	return c.operateIDs(ctx, change{service: "Submit", statusField: documentStatusField, wanted: []string{statusInReview, statusAudited}}, form, ids)
}

func (c *HTTPClient) AuditIDs(ctx context.Context, form Form, ids []string) error {
	return c.operateIDs(ctx, change{service: "Audit", statusField: documentStatusField, wanted: []string{statusAudited}}, form, ids)
}

func (c *HTTPClient) UnAuditIDs(ctx context.Context, form Form, ids []string) error {
	return c.operateIDs(ctx, change{service: "UnAudit", statusField: documentStatusField, wanted: []string{statusCreated, statusReopened}}, form, ids)
}

// Forbid switches base data off.
func (c *HTTPClient) Forbid(ctx context.Context, form Form, ids []string) error {
	return c.operateIDs(ctx, change{service: "ExecuteOperation", code: forbidOperation, statusField: forbidStatusField, wanted: []string{statusForbidden}}, form, ids)
}

// Enable switches base data on again.
func (c *HTTPClient) Enable(ctx context.Context, form Form, ids []string) error {
	return c.operateIDs(ctx, change{service: "ExecuteOperation", code: enableOperation, statusField: forbidStatusField, wanted: []string{statusEnabled}}, form, ids)
}

// Statuses returns the FDocumentStatus values of each number. A base data
// number can exist in several organizations, hence the list.
func (c *HTTPClient) Statuses(ctx context.Context, form Form, numbers []string) (map[string][]string, error) {
	form, numbers, err := numberTarget(form, numbers)
	if err != nil {
		return nil, err
	}
	return c.statusesOf(ctx, form, byNumber(form, numbers), documentStatusField)
}

// target selects documents by one field.
type target struct {
	field string
	// values are as Kingdee returns them, literals as a filter needs them.
	values, literals []string
	// data is how a write call names the documents.
	data map[string]any
}

func byNumber(form Form, numbers []string) target {
	t := target{field: form.NumberField, values: numbers, data: map[string]any{"Numbers": numbers}}
	for _, number := range numbers {
		t.literals = append(t.literals, quote(number))
	}
	return t
}

func byID(form Form, ids []string) target {
	t := target{field: form.KeyField, values: ids, data: map[string]any{"Ids": strings.Join(ids, ",")}}
	for _, id := range ids {
		literal := id
		if strings.Trim(id, "0123456789") != "" {
			literal = quote(id)
		}
		t.literals = append(t.literals, literal)
	}
	return t
}

func (c *HTTPClient) statusesOf(ctx context.Context, form Form, t target, statusField string) (map[string][]string, error) {
	rows, err := c.queryAll(ctx, BillQuery{
		FormID:       form.ID,
		FieldKeys:    t.field + "," + statusField,
		FilterString: t.field + " IN (" + strings.Join(t.literals, ",") + ")",
		OrderString:  form.KeyField + " ASC",
	}, "kingdee "+form.ID+" status query")
	if err != nil {
		return nil, err
	}
	statuses := map[string][]string{}
	for _, row := range rows {
		value := cellString(row, 0)
		statuses[value] = append(statuses[value], cellString(row, 1))
	}
	return statuses, nil
}

func numberTarget(form Form, numbers []string) (Form, []string, error) {
	return operationTarget(form, "document number", numbers, func(number string) bool { return number != "" })
}

// operationTarget trims values and drops repeated ones.
func operationTarget(form Form, kind string, values []string, valid func(string) bool) (Form, []string, error) {
	form, err := form.normalize()
	if err != nil {
		return form, nil, err
	}
	var unique []string
	for _, value := range values {
		value = strings.TrimSpace(value)
		if !valid(value) {
			return form, nil, invalidRequest("kingdee %s has an empty or invalid %s", form.ID, kind)
		}
		if !slices.Contains(unique, value) {
			unique = append(unique, value)
		}
	}
	if len(unique) == 0 || len(unique) > maxOperationNumbers {
		return form, nil, invalidRequest("kingdee %s needs 1 to %d of: %s", form.ID, maxOperationNumbers, kind)
	}
	return form, unique, nil
}

// change is one status change. code is only used by ExecuteOperation.
type change struct {
	service, code, statusField string
	wanted                     []string
}

func (c *HTTPClient) operateNumbers(ctx context.Context, service string, form Form, numbers []string, wanted ...string) error {
	form, numbers, err := numberTarget(form, numbers)
	if err != nil {
		return err
	}
	return c.operate(ctx, change{service: service, statusField: documentStatusField, wanted: wanted}, form, byNumber(form, numbers))
}

func (c *HTTPClient) operateIDs(ctx context.Context, ch change, form Form, ids []string) error {
	form, ids, err := operationTarget(form, "internal ID", ids, validID.MatchString)
	if err != nil {
		return err
	}
	return c.operate(ctx, ch, form, byID(form, ids))
}

// operate runs one status change. A refused or unanswered call still counts as
// done when every document already has one of the wanted statuses.
func (c *HTTPClient) operate(ctx context.Context, ch change, form Form, t target) error {
	err := c.sendOperation(ctx, ch, form.ID, t)
	if class := transport.ClassOf(err); class != transport.ClassRejected && class != transport.ClassUnknown {
		return err
	}
	statuses, queryErr := c.statusesOf(ctx, form, t, ch.statusField)
	if queryErr != nil {
		return err
	}
	for _, value := range t.values {
		if len(statuses[value]) == 0 {
			return err
		}
		for _, status := range statuses[value] {
			if !slices.Contains(ch.wanted, status) {
				return err
			}
		}
	}
	return nil
}

func (c *HTTPClient) sendOperation(ctx context.Context, ch change, formID string, t target) error {
	payload := map[string]any{"formid": formID, "data": t.data}
	name := ch.service
	if ch.code != "" {
		name, payload["opNumber"] = ch.code, ch.code
	}
	operation := "kingdee " + formID + " " + strings.ToLower(name)
	reply, err := c.invoke(ctx, ch.service, operation, payload)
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
