package beisen

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// pageSize is the most rows or IDs Beisen allows per request.
const pageSize = 300

// Every request names its columns: without them Beisen returns ID numbers,
// home addresses and more.
var (
	organizationColumns = []string{"OId", "Code", "Name", "POIdOrgAdmin", "BroadType", "Status", "IsVirtualOrg"}
	employmentColumns   = []string{"UserID", "JobNumber", "OIdDepartment", "OIdJobPosition", "EmployeeStatus", "EmployType", "ServiceType", "EntryDate", "StartDate", "LastWorkDate"}
	employeeColumns     = slices.Insert(slices.Clone(employmentColumns), 1, "Name")
	positionColumns     = []string{"OId", "Code", "Name", "Status"}
)

// Values of the option parameter of GetServiceInfoByIds.
const (
	optionByConditions = 0
	optionLatestMain   = 1
)

func request(columns []string, fields map[string]any) map[string]any {
	fields["columns"] = columns
	fields["isWithDeleted"] = false
	fields["enableTranslate"] = true
	return fields
}

func incomplete(list, reason string) error {
	return transport.WithClass(transport.ClassTransient, fmt.Errorf("invalid_response: beisen %s list is incomplete (%s)", list, reason))
}

func queryDate(day time.Time) string { return day.In(transport.ChinaTime).Format(time.DateOnly) }

// TestConnection gets an access token and reads the root organization.
func (c *HTTPClient) TestConnection(ctx context.Context) error {
	options, err := c.options()
	if err != nil {
		return err
	}
	var reply struct {
		Data []organizationData `json:"data"`
	}
	if err := c.call(ctx, "Organization/GetByIds", "beisen organization query", request(organizationColumns, map[string]any{"oIds": []int64{options.RootOrgID}}), &reply); err != nil {
		return err
	}
	if !slices.ContainsFunc(reply.Data, func(o organizationData) bool { return o.OID == options.RootOrgID }) {
		return connectionError(fmt.Sprintf("configuration_error: beisen organization %d does not exist", options.RootOrgID))
	}
	return nil
}

// Organizations returns the root organization and everything below it as of
// day, including disabled and virtual ones.
func (c *HTTPClient) Organizations(ctx context.Context, day time.Time) ([]Organization, error) {
	options, err := c.options()
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data map[string][]organizationData `json:"data"`
	}
	body := request(organizationColumns, map[string]any{"oIds": []int64{options.RootOrgID}, "isWithSelf": true, "isWithDisable": true, "queryDate": queryDate(day)})
	if err := c.call(ctx, "Organization/GetSubOrganizationTrees", "beisen organization tree query", body, &reply); err != nil {
		return nil, err
	}
	var organizations []Organization
	hasRoot := false
	for _, data := range reply.Data[strconv.FormatInt(options.RootOrgID, 10)] {
		hasRoot = hasRoot || data.OID == options.RootOrgID
		organizations = append(organizations, data.organization())
	}
	if !hasRoot {
		return nil, incomplete("organization", "the root organization is missing")
	}
	return organizations, nil
}

// Employees returns everybody employed on day with their main employment:
// the one in force that day, or with latest the newest one, which can start in
// the future. It returns either all of them or an error.
func (c *HTTPClient) Employees(ctx context.Context, day time.Time, latest bool) ([]Employee, error) {
	options, err := c.options()
	if err != nil {
		return nil, err
	}
	return c.employees(ctx, options, day, latest, options.EmployTypes)
}

// AllEmployees is Employees for day without the connection's employment types,
// to find out which ones exist. The documents do not say whether Beisen then
// returns every type or a default selection.
func (c *HTTPClient) AllEmployees(ctx context.Context, day time.Time) ([]Employee, error) {
	options, err := c.options()
	if err != nil {
		return nil, err
	}
	return c.employees(ctx, options, day, false, nil)
}

// employees sends null for nil employTypes.
func (c *HTTPClient) employees(ctx context.Context, options transport.AuthOptions, day time.Time, latest bool, employTypes []int) ([]Employee, error) {
	var employees []Employee
	seen := map[int64]bool{}
	scrollID := ""
	for {
		var page struct {
			ScrollID string `json:"scrollId"`
			Last     bool   `json:"isLastData"`
			Total    int    `json:"total"`
			Data     []struct {
				Employee struct {
					UserID int64  `json:"userID"`
					Name   string `json:"name"`
				} `json:"employeeInfo"`
				Record employmentData `json:"recordInfo"`
			} `json:"data"`
		}
		body := request(employeeColumns, map[string]any{
			"orgOId": options.RootOrgID, "includeSubOrg": true, "isWithDisable": true, "queryDate": queryDate(day),
			"employType": employTypes, "isGetLatestRecord": latest, "withDisabled": false,
			"scrollId": scrollID, "capacity": pageSize,
		})
		if err := c.call(ctx, "Employee/GetEmployeeOfOrganization", "beisen employee query", body, &page); err != nil {
			return nil, err
		}
		for _, data := range page.Data {
			employee := Employee{Name: strings.TrimSpace(data.Employee.Name), Employment: data.Record.employment()}
			employee.UserID = data.Employee.UserID
			switch {
			case employee.UserID == 0:
				return nil, incomplete("employee", "an employee has no ID")
			case seen[employee.UserID]:
				return nil, incomplete("employee", "an employee is repeated")
			}
			seen[employee.UserID] = true
			employees = append(employees, employee)
		}
		switch {
		case len(employees) > page.Total || page.Last && len(employees) != page.Total:
			return nil, incomplete("employee", fmt.Sprintf("expected %d rows, got %d", page.Total, len(employees)))
		case page.Last && len(employees) == 0:
			return nil, incomplete("employee", "no employees")
		case page.Last:
			return employees, nil
		case len(page.Data) == 0:
			return nil, incomplete("employee", "an empty page before the end")
		case page.ScrollID == "":
			return nil, incomplete("employee", "a page is missing its scroll ID")
		}
		scrollID = page.ScrollID
	}
}

// Employments returns the employment records of the given people, who may have
// left: only the newest main one of each, or with latestOnly false all records
// including second jobs. People Beisen does not know are missing from the
// result.
func (c *HTTPClient) Employments(ctx context.Context, userIDs []int64, latestOnly bool) ([]Employment, error) {
	var employments []Employment
	for batch := range slices.Chunk(unique(userIDs), pageSize) {
		fields := map[string]any{"oIds": batch, "option": optionLatestMain}
		if !latestOnly {
			// Null means every type; leaving them out means only main ones.
			fields["option"], fields["employType"], fields["serviceType"] = optionByConditions, nil, nil
		}
		var reply struct {
			Data []employmentData `json:"data"`
		}
		if err := c.call(ctx, "Employee/GetServiceInfoByIds", "beisen employment query", request(employmentColumns, fields), &reply); err != nil {
			return nil, err
		}
		for _, data := range reply.Data {
			employments = append(employments, data.employment())
		}
	}
	return employments, nil
}

// Positions returns the given positions. Unknown ones are missing from the
// result.
func (c *HTTPClient) Positions(ctx context.Context, oids []string) ([]Position, error) {
	var positions []Position
	for batch := range slices.Chunk(unique(oids), pageSize) {
		var reply struct {
			Data []positionData `json:"data"`
		}
		if err := c.call(ctx, "Position/GetByOIds", "beisen position query", request(positionColumns, map[string]any{"oIds": batch}), &reply); err != nil {
			return nil, err
		}
		for _, data := range reply.Data {
			positions = append(positions, Position{OID: data.OID, Code: strings.TrimSpace(data.Code), Name: strings.TrimSpace(data.Name), Active: data.Status == activeStatus})
		}
	}
	return positions, nil
}

// unique drops repeated and empty IDs and keeps the order.
func unique[T comparable](ids []T) []T {
	var zero T
	seen := map[T]bool{zero: true}
	var kept []T
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			kept = append(kept, id)
		}
	}
	return kept
}
