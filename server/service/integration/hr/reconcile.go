package hr

import (
	"context"
	"fmt"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
)

// Checks compares what the flows last read from Beisen with Kingdee: whether
// everything is there and switched on or off. Names and parents are not
// compared.
func Checks() []reconcile.Check { return checksWith(DefaultFields()) }

func checksWith(fields FieldMap) []reconcile.Check {
	build := func(flow, title string, form FormFields) reconcile.Check {
		return reconcile.Check{Name: flow, Title: title, Active: reconcile.FlowEnabled(flow), Run: func(ctx context.Context, s *reconcile.Sources) (reconcile.Result, error) {
			return compareDocuments(ctx, s, flow, form, fields.Assignment)
		}}
	}
	return []reconcile.Check{
		build(departmentFlow, "北森部门 ↔ 金蝶部门", fields.Department),
		build(positionFlow, "北森岗位 ↔ 金蝶岗位", fields.Position),
		build(employeeFlow, "北森员工 ↔ 金蝶员工和任岗", fields.Employee),
	}
}

// known is a Beisen object as the flow has seen it.
type known struct {
	state, status string
	since         int64 // of the state, in milliseconds
}

func knownObjects(s *reconcile.Sources, flow string) (map[string]known, error) {
	statuses, err := s.TaskStatuses(flow)
	if err != nil {
		return nil, err
	}
	var rows []integrationModel.HubSourceItem
	if err := s.DB.Where("flow = ?", flow).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	objects := make(map[string]known, len(rows))
	for _, row := range rows {
		objects[row.BizKey] = known{row.State, statuses[row.BizKey], row.UpdatedAt.UnixMilli()}
	}
	return objects, nil
}

func compareDocuments(ctx context.Context, s *reconcile.Sources, flow string, form, assignment FormFields) (reconcile.Result, error) {
	var result reconcile.Result
	if _, err := s.Polled(flow); err != nil {
		return result, err
	}
	client, err := s.Kingdee()
	if err != nil {
		return result, err
	}
	sourceField, err := client.BeisenIDField()
	if err != nil {
		return result, err
	}
	// The flow goes on meanwhile. Only what is the same before and after
	// reading Kingdee can be compared.
	before, err := knownObjects(s, flow)
	if err != nil {
		return result, err
	}
	items, err := Load(ctx, client, form.WithSource(sourceField), "")
	if err != nil {
		return result, err
	}
	var assignments []Item
	if flow == employeeFlow {
		if assignments, err = Load(ctx, client, assignment.WithSource(sourceField), ""); err != nil {
			return result, err
		}
	}
	after, err := knownObjects(s, flow)
	if err != nil {
		return result, err
	}

	if len(items) == 0 && len(after) > 0 {
		return result, reconcile.Problem("金蝶没有返回任何资料，请核对集成用户的查询权限和字段标识")
	}

	bySource := map[string][]Item{}
	for _, item := range items {
		if item.SourceID != "" {
			bySource[item.SourceID] = append(bySource[item.SourceID], item)
		}
	}
	assigned := map[string]int{} // enabled assignments of this flow by person
	for _, item := range assignments {
		if person, _, ok := strings.Cut(item.SourceID, ":"); ok && !item.Disabled {
			assigned[person]++
		}
	}
	for key, object := range after {
		if before[key] != object || object.status != integrationModel.HubStatusSuccess {
			continue // the task page shows it
		}
		result.Compared++
		found := bySource[key]
		if len(found) > 1 {
			result.Add(key, reconcile.TargetRepeated, fmt.Sprintf("金蝶有 %d 条资料写了同一个北森 ID，内码 %s、%s 等", len(found), found[0].ID, found[1].ID))
			continue
		}
		switch hub.SourceState(object.state) {
		case hub.SourceActive:
			switch {
			case len(found) == 0:
				result.Add(key, reconcile.TargetMissing, "北森在用，金蝶查不到带这个北森 ID 的资料")
			case found[0].Disabled:
				result.Add(key, reconcile.TargetDisabled, fmt.Sprintf("北森在用，金蝶已禁用（内码 %s）", found[0].ID))
			case flow == employeeFlow && assigned[key] == 0:
				result.Add(key, reconcile.AssignmentMissing, fmt.Sprintf("员工（内码 %s）没有平台建立的、启用的任岗", found[0].ID))
			case flow == employeeFlow && assigned[key] > 1:
				result.Add(key, reconcile.AssignmentRepeated, fmt.Sprintf("员工（内码 %s）有 %d 条平台建立的任岗在启用，应只有 1 条", found[0].ID, assigned[key]))
			}
		case hub.SourceInactive:
			if len(found) == 0 || found[0].Disabled || flow == employeeFlow && s.Now.Sub(time.UnixMilli(object.since)) < (archiveAfterDays+2)*24*time.Hour {
				continue
			}
			result.Add(key, reconcile.TargetEnabled, fmt.Sprintf("北森已停用或已离职，金蝶还在启用（内码 %s）", found[0].ID))
		}
	}
	for key, found := range bySource {
		if _, exists := after[key]; exists {
			continue
		}
		for _, item := range found {
			if !item.Disabled {
				result.Compared++
				result.Add(key, reconcile.SourceUnknown, fmt.Sprintf("金蝶资料（内码 %s）写的北森 ID，在平台读到的北森数据里没有，请核对有没有填错", item.ID))
				break
			}
		}
	}
	return result, nil
}
