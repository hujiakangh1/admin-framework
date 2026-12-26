package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	// pageSize is the most approvals Feishu allows per page.
	pageSize = 200
	// maxSpan keeps a query within the 30 days Feishu allows, both ends included.
	maxSpan = 30*24*time.Hour - time.Millisecond
	// maxIdlePages is how many pages in a row may bring no new approval. Feishu
	// drops reverted approvals from a page, so a page can be empty.
	maxIdlePages = 10

	activeStatus   = "ACTIVE"
	approvedStatus = "APPROVED"
)

func invalidArgument(text string) error {
	return transport.WithClass(transport.ClassRejected, errors.New("configuration_error: "+text))
}

// ApprovedInstances lists the approved requests of one approval that were
// started from from to to. Feishu leaves out reverted requests. An incomplete
// list is an error.
func (c *HTTPClient) ApprovedInstances(ctx context.Context, approvalCode string, from, to time.Time) ([]Approval, error) {
	if strings.TrimSpace(approvalCode) == "" {
		return nil, invalidArgument("feishu approval code is required")
	}
	if to.Before(from) {
		return nil, invalidArgument("feishu approval query ends before it starts")
	}
	var approvals []Approval
	seen := map[string]bool{}
	for start := from; !start.After(to); {
		end := start.Add(maxSpan)
		if end.After(to) {
			end = to
		}
		var err error
		if approvals, err = c.approvedWithin(ctx, approvalCode, start, end, approvals, seen); err != nil {
			return nil, err
		}
		start = end.Add(time.Millisecond)
	}
	return approvals, nil
}

func (c *HTTPClient) approvedWithin(ctx context.Context, approvalCode string, from, to time.Time, approvals []Approval, seen map[string]bool) ([]Approval, error) {
	const operation = "feishu approval query"
	body := map[string]string{
		"approval_code":            approvalCode,
		"instance_status":          approvedStatus,
		"instance_start_time_from": strconv.FormatInt(from.UnixMilli(), 10),
		"instance_start_time_to":   strconv.FormatInt(to.UnixMilli(), 10),
	}
	query := url.Values{"page_size": {strconv.Itoa(pageSize)}}
	for idle := 0; ; {
		var page struct {
			List []struct {
				Instance struct {
					Code      string `json:"code"`
					SerialID  string `json:"serial_id"`
					Status    string `json:"status"`
					StartTime millis `json:"start_time"`
					EndTime   millis `json:"end_time"`
				} `json:"instance"`
			} `json:"instance_list"`
			HasMore   bool   `json:"has_more"`
			PageToken string `json:"page_token"`
		}
		if err := c.call(ctx, request{method: http.MethodPost, endpoint: "approval/v4/instances/query", operation: operation, query: query, body: body}, &page); err != nil {
			return nil, err
		}
		idle++
		for _, item := range page.List {
			instance := item.Instance
			if instance.Code == "" {
				return nil, unexpectedResponse(operation)
			}
			// The query may lag behind a change of the status.
			if strings.EqualFold(instance.Status, approvedStatus) && !seen[instance.Code] {
				seen[instance.Code], idle = true, 0
				approvals = append(approvals, Approval{
					InstanceCode: instance.Code, SerialNumber: instance.SerialID,
					StartedAt: time.Time(instance.StartTime), EndedAt: time.Time(instance.EndTime),
				})
			}
		}
		if !page.HasMore {
			return approvals, nil
		}
		// The token may stay the same on every page, so only a list that brings
		// nothing new for a while counts as endless.
		if page.PageToken == "" || idle >= maxIdlePages {
			return nil, transport.WithClass(transport.ClassTransient, errors.New("invalid_response: "+operation+" did not return the next page"))
		}
		query.Set("page_token", page.PageToken)
	}
}

// Instance reads one approval request with its form.
func (c *HTTPClient) Instance(ctx context.Context, code string) (Instance, error) {
	const operation = "feishu approval instance"
	var data struct {
		Code         string `json:"instance_code"`
		ApprovalCode string `json:"approval_code"`
		ApprovalName string `json:"approval_name"`
		SerialNumber string `json:"serial_number"`
		Status       string `json:"status"`
		Reverted     bool   `json:"reverted"`
		OpenID       string `json:"open_id"`
		DepartmentID string `json:"department_id"`
		EndTime      millis `json:"end_time"`
		RevertedCode string `json:"reverted_instance_code"`
		ModifiedCode string `json:"modified_instance_code"`
		Form         string `json:"form"`
	}
	if err := c.read(ctx, "approval/v4/instances/", code, operation, url.Values{"user_id_type": {"open_id"}}, &data); err != nil {
		return Instance{}, err
	}
	widgets, ok := parseForm[Widget](data.Form)
	// One that does not count any more has to be recognized even without a form.
	needsForm := strings.EqualFold(data.Status, "APPROVED") && !data.Reverted
	if data.Code == "" || (!ok && needsForm) {
		return Instance{}, unexpectedResponse(operation)
	}
	return Instance{
		Code: data.Code, ApprovalCode: data.ApprovalCode, ApprovalName: data.ApprovalName, SerialNumber: data.SerialNumber,
		Status: data.Status, Reverted: data.Reverted, ApplicantOpenID: data.OpenID, DepartmentID: data.DepartmentID,
		EndedAt: time.Time(data.EndTime), RevertedCode: data.RevertedCode, ModifiedCode: data.ModifiedCode, Widgets: widgets,
	}, nil
}

// Definition reads the current form of an approval.
func (c *HTTPClient) Definition(ctx context.Context, approvalCode string) (Definition, error) {
	const operation = "feishu approval definition"
	var data struct {
		Name   string `json:"approval_name"`
		Status string `json:"status"`
		Form   string `json:"form"`
	}
	if err := c.read(ctx, "approval/v4/approvals/", approvalCode, operation, nil, &data); err != nil {
		return Definition{}, err
	}
	fields, ok := parseForm[Field](data.Form)
	if !ok {
		return Definition{}, unexpectedResponse(operation)
	}
	return Definition{Name: data.Name, Active: data.Status == activeStatus, Fields: fields}, nil
}

// EmployeeNumber returns "" when the user has no employee number, or the app
// may not read it. The reply also holds a phone number and more, which is
// never decoded.
func (c *HTTPClient) EmployeeNumber(ctx context.Context, openID string) (string, error) {
	const operation = "feishu user"
	var data struct {
		User *struct {
			EmployeeNo string `json:"employee_no"`
		} `json:"user"`
	}
	if err := c.read(ctx, "contact/v3/users/", openID, operation, url.Values{"user_id_type": {"open_id"}}, &data); err != nil {
		return "", err
	}
	if data.User == nil {
		return "", unexpectedResponse(operation)
	}
	return strings.TrimSpace(data.User.EmployeeNo), nil
}

// DepartmentName returns the name of the department with this
// open_department_id. Feishu leaves the name out when the app may not read it.
func (c *HTTPClient) DepartmentName(ctx context.Context, departmentID string) (string, error) {
	const operation = "feishu department"
	var data struct {
		Department *struct {
			Name string `json:"name"`
		} `json:"department"`
	}
	if err := c.read(ctx, "contact/v3/departments/", departmentID, operation, url.Values{"department_id_type": {"open_department_id"}}, &data); err != nil {
		return "", err
	}
	if data.Department == nil {
		return "", unexpectedResponse(operation)
	}
	name := strings.TrimSpace(data.Department.Name)
	if name == "" {
		return "", connectionError("configuration_error: feishu returned no department name; the app needs the permission contact:department.base:readonly")
	}
	return name, nil
}

// read gets one object by its ID.
func (c *HTTPClient) read(ctx context.Context, path, id, operation string, query url.Values, data any) error {
	if strings.TrimSpace(id) == "" {
		return invalidArgument(operation + " ID is required")
	}
	return c.call(ctx, request{method: http.MethodGet, endpoint: path + url.PathEscape(id), operation: operation, query: query}, data)
}

// parseForm decodes a form, which Feishu sends as a JSON list inside a string.
func parseForm[T any](form string) ([]T, bool) {
	var list []T
	err := json.Unmarshal([]byte(form), &list)
	return list, err == nil && list != nil
}
