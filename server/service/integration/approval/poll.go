package approval

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// pollWindow is how far back approvals are looked for, by their start: that
	// is what Feishu searches by. It is just short of 90 days so that three
	// queries cover it.
	pollWindow = recentDays*24*time.Hour - time.Millisecond
	// handOverSize is how many approvals are saved at once.
	handOverSize = 100
)

// Flows lists the flows that turn approvals into Kingdee documents.
func Flows() []hub.Flow {
	flows := make([]hub.Flow, len(documentFlows))
	for i, f := range documentFlows {
		flows[i] = f.flow()
	}
	return flows
}

// poll hands over what was approved since the last time, and what was reverted
// after it had been handed over. A form that fails does not stop the others.
func (f documentFlow) poll(ctx context.Context, p *hub.PollRun) error {
	books, err := p.Kingdee()
	if err != nil {
		return err
	}
	if _, err := books.ApprovalNoField(); err != nil {
		return err
	}
	directory, err := p.Feishu()
	if err != nil {
		return err
	}
	forms, err := ListForms(p.DB())
	if err != nil {
		return err
	}
	now := f.now().UTC().Truncate(time.Millisecond)
	var failures []string
	for _, form := range forms {
		if form.Purpose != f.purpose || form.StartAt == nil {
			continue
		}
		err := pollForm(ctx, p, directory, form, now)
		if err == nil {
			continue
		}
		// Without a class it is about this system, not about the form.
		var classified *transport.Error
		if !errors.As(err, &classified) || classified.Class == transport.ClassConnection {
			return err
		}
		name := form.Name
		if name == "" {
			name = form.ApprovalCode
		}
		failures = append(failures, fmt.Sprintf("“%s”：%s", name, err))
	}
	if len(failures) > 0 {
		return hub.Manual("form_failed", strings.Join(failures, "；"))
	}
	return nil
}

func pollForm(ctx context.Context, p *hub.PollRun, directory *feishu.HTTPClient, form Form, now time.Time) error {
	from := now.Add(-pollWindow)
	var items []integrationModel.HubApprovalItem
	if err := p.DB().Where("approval_code = ? AND started_at >= ?", form.ApprovalCode, from).Order("id").Find(&items).Error; err != nil {
		return err
	}
	revertable := slices.ContainsFunc(items, func(item integrationModel.HubApprovalItem) bool { return !item.Reverted })
	if !form.Enabled && !revertable {
		return nil
	}
	approvals, err := directory.ApprovedInstances(ctx, form.ApprovalCode, from, now)
	if _, ok := refused(err); ok && !form.Enabled {
		return nil // replaced, and then deleted in Feishu
	}
	if err != nil {
		return err
	}
	listed := make(map[string]bool, len(approvals))
	for _, approval := range approvals {
		listed[approval.InstanceCode] = true
	}
	if form.Enabled {
		if err := handOver(p, newItems(form, approvals, items, now)...); err != nil {
			return err
		}
	}
	return findReverts(ctx, p, directory, items, listed)
}

// newItems lists the approvals that count for the form and are not known yet.
// A known one never comes back, whatever changes about it: a person may have
// entered its document by hand, or deleted it. One without an end time goes to
// a person.
func newItems(form Form, approvals []feishu.Approval, known []integrationModel.HubApprovalItem, now time.Time) []integrationModel.HubApprovalItem {
	seen := make(map[string]bool, len(known))
	for _, item := range known {
		seen[item.InstanceCode] = true
	}
	var fresh []integrationModel.HubApprovalItem
	for _, approval := range approvals {
		if seen[approval.InstanceCode] || !approval.EndedAt.IsZero() && approval.EndedAt.Before(*form.StartAt) {
			continue
		}
		fresh = append(fresh, integrationModel.HubApprovalItem{
			KeyHash:      integrationModel.HubKeyHash(form.ApprovalCode, approval.InstanceCode),
			ApprovalCode: form.ApprovalCode, InstanceCode: approval.InstanceCode, BizKey: externalNo(approval),
			StartedAt: startOf(approval, now), Version: versionOf(approval),
		})
	}
	return fresh
}

// findReverts looks at the approvals that the list does not have any more.
func findReverts(ctx context.Context, p *hub.PollRun, directory *feishu.HTTPClient, items []integrationModel.HubApprovalItem, listed map[string]bool) error {
	var unread error
	for _, item := range items {
		if item.Reverted || listed[item.InstanceCode] {
			continue
		}
		instance, err := directory.Instance(ctx, item.InstanceCode)
		if err != nil {
			err = fmt.Errorf("读不到审批 %s：%w", item.BizKey, err)
			if ctx.Err() != nil || transport.ClassOf(err) == transport.ClassConnection {
				return err
			}
			if unread == nil {
				unread = err // the others can still be read
			}
			continue
		}
		if !revertedInstance(instance) {
			continue
		}
		item.Version, item.Reverted = item.Version+1, true
		if err := handOver(p, item); err != nil {
			return err
		}
	}
	return unread
}

// handOver gives approvals to the flow and then remembers them. Stopped in
// between, it does so again next time, and the hub drops what it knows.
func handOver(p *hub.PollRun, items ...integrationModel.HubApprovalItem) error {
	for page := range slices.Chunk(items, handOverSize) {
		changes := make([]hub.Change, len(page))
		rows := make([]integrationModel.HubApprovalItem, len(page))
		for i, item := range page {
			changes[i] = hub.Change{BizKey: item.BizKey, Version: item.Version, Payload: task{item.ApprovalCode, item.InstanceCode, item.Reverted}}
			rows[i] = item
			rows[i].HubModel = integrationModel.HubModel{} // the key hash finds the row
		}
		if err := p.Emit(changes, time.Time{}); err != nil {
			return err
		}
		if err := saveItems(p.DB(), rows); err != nil {
			return err
		}
	}
	return nil
}

func saveItems(db *gorm.DB, rows []integrationModel.HubApprovalItem) error {
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"version", "reverted", "updated_at"}),
	}).Create(&rows).Error
}

// externalNo is the business key of an approval, and its number in Kingdee. The
// serial number is for people; the instance code keeps it unique.
func externalNo(approval feishu.Approval) string {
	if approval.SerialNumber == "" {
		return approval.InstanceCode
	}
	return approval.SerialNumber + "_" + approval.InstanceCode
}

func versionOf(approval feishu.Approval) int64 {
	switch {
	case !approval.EndedAt.IsZero():
		return approval.EndedAt.UnixMilli()
	case !approval.StartedAt.IsZero():
		return approval.StartedAt.UnixMilli()
	}
	return 1
}

func startOf(approval feishu.Approval, now time.Time) time.Time {
	switch {
	case !approval.StartedAt.IsZero():
		return approval.StartedAt.UTC()
	case !approval.EndedAt.IsZero():
		return approval.EndedAt.UTC()
	}
	return now
}
