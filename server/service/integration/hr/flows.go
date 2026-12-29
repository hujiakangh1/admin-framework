package hr

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

const interval = 30 * time.Minute

// Flows lists the flows from Beisen to Kingdee in the order to switch them on.
func Flows() []hub.Flow { return flowsWith(DefaultFields()) }

func flowsWith(fields FieldMap) []hub.Flow {
	return []hub.Flow{departmentSync{fields}.flow(), positionSync{fields}.flow(), employeeSync{fields}.flow()}
}

// organizationTree reads the organizations and refuses a tree without any
// company, in which every company would pass for a department.
func organizationTree(ctx context.Context, client *beisen.HTTPClient, companyTypes []string, day time.Time) ([]beisen.Organization, error) {
	organizations, err := client.Organizations(ctx, day)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(organizations, func(o beisen.Organization) bool { return slices.Contains(companyTypes, o.BroadType) }) {
		return nil, transport.WithClass(transport.ClassConnection, errors.New("configuration_error: 北森组织里没有 companyTypes 指定的机构，请核对组织大类代码"))
	}
	return organizations, nil
}
