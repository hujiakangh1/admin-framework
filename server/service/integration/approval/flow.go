package approval

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

const pollInterval = 10 * time.Minute

// task is the source data of one approval. The hub compares it with the last
// one, so another field would make every old task look changed.
type task struct {
	ApprovalCode string `json:"approvalCode"`
	InstanceCode string `json:"instanceCode"`
	Reverted     bool   `json:"reverted,omitempty"`
}

// documentFlow creates the documents of one purpose. Its name is stored with
// every task and must not change.
type documentFlow struct {
	purpose, name, title string
	now                  func() time.Time
}

var documentFlows = []documentFlow{
	{PurposeExpense, "feishu_expense", "飞书报销 → 费用报销单", time.Now},
	{PurposePayment, "feishu_payment", "飞书付款 → 付款申请单", time.Now},
	{PurposeContract, "feishu_contract", "飞书销售合同 → 销售订单", time.Now},
}

func (f documentFlow) flow() hub.Flow {
	return hub.Flow{Name: f.name, Title: f.title, Interval: pollInterval, Poll: f.poll, Steps: []hub.Step{{Name: "create", Title: "生成单据", Run: f.create}}}
}

// documentForm is the Kingdee form of the purpose.
func (f documentFlow) documentForm() kingdee.Form {
	documents := Documents()
	i := slices.IndexFunc(documents, func(d Document) bool { return d.Purpose == f.purpose })
	return kingdee.Form{ID: documents[i].Form}
}

// revertedInstance tells that an approval does not count any more.
func revertedInstance(instance feishu.Instance) bool {
	return instance.Reverted || slices.ContainsFunc([]string{"REJECTED", "CANCELED", "DELETED"}, func(status string) bool {
		return strings.EqualFold(instance.Status, status)
	})
}

// create saves one document for an approved request. It only ever adds a
// document, and none when in doubt.
func (f documentFlow) create(ctx context.Context, x *hub.Exec) error {
	books, err := x.Kingdee()
	if err != nil {
		return err
	}
	noField, err := books.ApprovalNoField()
	if err != nil {
		return err
	}
	var in task
	if err := x.Decode(&in); err != nil {
		return err
	}
	if in.Reverted {
		return f.checkReverted(ctx, x, books, noField)
	}
	form, err := findForm(x.DB(), in.ApprovalCode)
	if err != nil {
		return err
	}
	if form == nil {
		return hub.Manual("form_missing", fmt.Sprintf("“审批表单”里没有这张审批所属的表单（审批定义代码 %s）", in.ApprovalCode))
	}
	directory, err := x.Feishu()
	if err != nil {
		return err
	}
	instance, err := directory.Instance(ctx, in.InstanceCode)
	if err != nil {
		return err
	}
	switch {
	case instance.RevertedCode != "":
		x.Note("这是一张撤销申请，不生成单据")
		return nil
	case revertedInstance(instance):
		return f.checkReverted(ctx, x, books, noField)
	case !strings.EqualFold(instance.Status, approved):
		// The list of approved requests can be ahead of the detail.
		return hub.Wait("飞书审批详情还不是“已通过”")
	}

	// An earlier run may have saved the document without getting to record it.
	// Then it counts, whatever has been changed since: a person who is told that
	// there is none would enter another.
	target := f.documentForm()
	saved, err := books.FindByExternalNo(ctx, target, noField, x.BizKey)
	if err != nil {
		return err
	}
	if saved != nil {
		x.Note("金蝶里已有这张单据")
		return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, target.ID, *saved)
	}
	switch {
	case instance.ModifiedCode != "":
		return hub.Manual("approval_modified", fmt.Sprintf("这张审批修改了一张已通过的审批（飞书实例 %s），原审批可能已生成单据。请在金蝶核对并手工处理，再点“忽略”", instance.ModifiedCode))
	case instance.EndedAt.IsZero():
		return hub.Manual("end_time_missing", "飞书没有给出这张审批的通过时间，不知道是否在起始时间之后。请在金蝶手工录入，再点“忽略”")
	case form.StartAt == nil || instance.EndedAt.Before(*form.StartAt):
		return hub.Manual("before_start", "审批在表单的起始时间之前通过，不会自动生成单据。请在金蝶核对，没有录过的手工录入，再点“忽略”")
	}

	result, err := Convert(ctx, form.Config, instance, NewBaseData(x.DB(), directory, books))
	if err != nil {
		return err
	}
	if len(result.Problems) > 0 {
		return hub.Manual(result.Problems[0].Code, joinProblems(result.Problems))
	}
	ref, _, err := books.Create(ctx, kingdee.CreateRequest{Form: target, ExternalField: noField, ExternalNo: x.BizKey, Model: result.Model})
	if err != nil {
		return err
	}
	return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, target.ID, ref)
}

// checkReverted leaves it to Kingdee whether there is still something to do:
// a person may have deleted the document already.
func (f documentFlow) checkReverted(ctx context.Context, x *hub.Exec, books *kingdee.HTTPClient, noField string) error {
	ref, err := books.FindByExternalNo(ctx, f.documentForm(), noField, x.BizKey)
	if err != nil {
		return err
	}
	if ref != nil {
		return hub.Manual("approval_reverted", fmt.Sprintf("审批已撤销，但金蝶里已有单据 %s，请在金蝶处理后点“重试”或“忽略”", ref.Number))
	}
	x.Note("审批已撤销，金蝶里没有带这个审批编号的单据。手工录过的请自行处理")
	return nil
}

func joinProblems(problems []Problem) string {
	if len(problems) == 1 {
		return problems[0].Message
	}
	list := make([]string, len(problems))
	for i, problem := range problems {
		list[i] = fmt.Sprintf("%d. %s", i+1, problem.Message)
	}
	return fmt.Sprintf("共 %d 个问题：%s", len(problems), strings.Join(list, "；"))
}
