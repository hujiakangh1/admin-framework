package approval

import (
	"context"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
)

// Checks compares the approvals of each flow with the Kingdee documents.
func Checks() []reconcile.Check {
	titles := map[string]string{PurposeExpense: "飞书报销 ↔ 金蝶费用报销单", PurposePayment: "飞书付款 ↔ 金蝶付款申请单", PurposeContract: "飞书销售合同 ↔ 金蝶销售订单"}
	checks := make([]reconcile.Check, len(documentFlows))
	for i, f := range documentFlows {
		checks[i] = reconcile.Check{Name: f.name, Title: titles[f.purpose], Active: reconcile.FlowEnabled(f.name), Run: f.compare}
	}
	return checks
}

// compare looks at the approvals that the flow should have handled: those
// passed since the start of their form, among the ones the poll looks at.
func (f documentFlow) compare(ctx context.Context, s *reconcile.Sources) (reconcile.Result, error) {
	var result reconcile.Result
	until, err := s.Polled(f.name)
	if err != nil {
		return result, err
	}
	books, err := s.Kingdee()
	if err != nil {
		return result, err
	}
	noField, err := books.ApprovalNoField()
	if err != nil {
		return result, err
	}
	directory, err := s.Feishu()
	if err != nil {
		return result, err
	}
	forms, err := ListForms(s.DB)
	if err != nil {
		return result, err
	}
	var keys []string
	for _, form := range forms {
		if form.Purpose != f.purpose || !form.Enabled || form.StartAt == nil {
			continue
		}
		approvals, err := directory.ApprovedInstances(ctx, form.ApprovalCode, s.Now.Add(-pollWindow), s.Now)
		if err != nil {
			return result, err
		}
		for _, approval := range approvals {
			// Without an end time it is not clear that it counts.
			if approval.EndedAt.IsZero() || approval.EndedAt.Before(*form.StartAt) || approval.EndedAt.After(until) {
				continue
			}
			keys = append(keys, externalNo(approval))
		}
	}
	statuses, err := s.TaskStatuses(f.name)
	if err != nil {
		return result, err
	}
	var links []integrationModel.HubDocLink
	if err := s.DB.Where("flow = ?", f.name).Find(&links).Error; err != nil {
		return result, err
	}
	savedNo := make(map[string]string, len(links))
	for _, link := range links {
		savedNo[link.SourceNo] = link.TargetNo
	}
	var saved []string
	for _, key := range keys {
		result.Compared++
		status, handled := statuses[key]
		if !handled {
			result.Add(key, reconcile.NotHandled, "飞书已通过，平台没有处理这张审批")
			continue
		}
		// A success without a document has its reason in the task's log.
		if _, linked := savedNo[key]; linked && status == integrationModel.HubStatusSuccess {
			saved = append(saved, key)
		}
	}
	found, err := books.FindAllByExternalNo(ctx, f.documentForm(), noField, saved)
	if err != nil {
		return result, err
	}
	for _, key := range saved {
		reconcile.CompareDocument(&result, key, savedNo[key], found[key])
	}
	return result, nil
}
