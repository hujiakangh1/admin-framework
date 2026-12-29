package approval

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"gorm.io/gorm"
)

const (
	recentDays  = 90
	recentLimit = 10
	approved    = "APPROVED"
)

// ReadError says why an approval, Feishu or Kingdee could not be read. Its text
// is for the person at the page.
type ReadError struct {
	message string
	err     error
}

func (e *ReadError) Error() string { return e.message }
func (e *ReadError) Unwrap() error { return e.err }

// readError returns nil for a nil err. Errors of the connectors are safe to
// show.
func readError(prefix string, err error) error {
	if err == nil {
		return nil
	}
	return &ReadError{message: prefix + "：" + err.Error(), err: err}
}

// feishuReader and kingdeeReader say which system an error comes from.
type feishuReader struct{ client *feishu.HTTPClient }

func openFeishu(db *gorm.DB) (feishuReader, error) {
	client, _, err := integration.NewFeishuClient(db, 0)
	return feishuReader{client}, readError("飞书连接不可用，请检查“连接配置”", err)
}

func fromFeishu(err error) error { return readError("读取飞书失败", err) }

func (r feishuReader) EmployeeNumber(ctx context.Context, openID string) (string, error) {
	number, err := r.client.EmployeeNumber(ctx, openID)
	return number, fromFeishu(err)
}

func (r feishuReader) DepartmentName(ctx context.Context, departmentID string) (string, error) {
	name, err := r.client.DepartmentName(ctx, departmentID)
	return name, fromFeishu(err)
}

// kingdeeReader can only query, so nothing here can write to Kingdee.
type kingdeeReader struct{ client hr.Querier }

func openKingdee(db *gorm.DB) (kingdeeReader, error) {
	client, _, err := integration.NewKingdeeClient(db, 0)
	return kingdeeReader{client}, readError("金蝶连接不可用，请检查“连接配置”", err)
}

func (r kingdeeReader) Query(ctx context.Context, query kingdee.BillQuery) ([][]any, error) {
	rows, err := r.client.Query(ctx, query)
	return rows, readError("查询金蝶失败", err)
}

// ReadDefinition reads the fields that a Feishu form has now.
func ReadDefinition(ctx context.Context, db *gorm.DB, approvalCode string) (feishu.Definition, error) {
	approvalCode, err := cleanApprovalCode(approvalCode)
	if err != nil {
		return feishu.Definition{}, err
	}
	reader, err := openFeishu(db)
	if err != nil {
		return feishu.Definition{}, err
	}
	definition, err := reader.client.Definition(ctx, approvalCode)
	return definition, fromFeishu(err)
}

// Recent is an approval that can be tried.
type Recent struct {
	InstanceCode string     `json:"instanceCode"`
	SerialNumber string     `json:"serialNumber"`
	EndedAt      *time.Time `json:"endedAt"` // null when Feishu gives none
}

// RecentApprovals lists the last approved requests of a form, the latest first.
func RecentApprovals(ctx context.Context, db *gorm.DB, approvalCode string, now time.Time) ([]Recent, error) {
	approvalCode, err := cleanApprovalCode(approvalCode)
	if err != nil {
		return nil, err
	}
	reader, err := openFeishu(db)
	if err != nil {
		return nil, err
	}
	approvals, err := reader.client.ApprovedInstances(ctx, approvalCode, now.AddDate(0, 0, -recentDays), now)
	if err != nil {
		return nil, fromFeishu(err)
	}
	slices.SortStableFunc(approvals, func(a, b feishu.Approval) int { return b.EndedAt.Compare(a.EndedAt) })
	recent := make([]Recent, 0, recentLimit)
	for _, item := range approvals[:min(len(approvals), recentLimit)] {
		entry := Recent{InstanceCode: item.InstanceCode, SerialNumber: item.SerialNumber}
		if !item.EndedAt.IsZero() {
			entry.EndedAt = &item.EndedAt
		}
		recent = append(recent, entry)
	}
	return recent, nil
}

// TrialRequest tries a configuration that need not be saved.
type TrialRequest struct {
	ApprovalCode string `json:"approvalCode"`
	InstanceCode string `json:"instanceCode"`
	Config       Config `json:"config"`
}

// Trial shows what would be written to Kingdee. It holds what people filled in,
// so it is neither stored nor logged.
type Trial struct {
	SerialNumber string    `json:"serialNumber"`
	Lines        []Line    `json:"lines"`
	Problems     []Problem `json:"problems"`
}

// RunTrial converts one approved request without writing anything.
func RunTrial(ctx context.Context, db *gorm.DB, req TrialRequest) (Trial, error) {
	approvalCode, err := cleanApprovalCode(req.ApprovalCode)
	if err != nil {
		return Trial{}, err
	}
	if err := req.Config.Validate(); err != nil {
		return Trial{}, err
	}
	instanceCode := strings.TrimSpace(req.InstanceCode)
	if instanceCode == "" {
		return Trial{}, &ReadError{message: "请选择一张审批"}
	}
	directory, err := openFeishu(db)
	if err != nil {
		return Trial{}, err
	}
	target, err := openKingdee(db)
	if err != nil {
		return Trial{}, err
	}
	instance, err := directory.client.Instance(ctx, instanceCode)
	switch {
	case err != nil:
		return Trial{}, fromFeishu(err)
	case !strings.EqualFold(instance.ApprovalCode, approvalCode):
		return Trial{}, &ReadError{message: "这张审批不属于所选表单"}
	case !strings.EqualFold(instance.Status, approved) || instance.Reverted:
		return Trial{}, &ReadError{message: "只能用已通过的审批试算"}
	case instance.RevertedCode != "" || instance.ModifiedCode != "":
		return Trial{}, &ReadError{message: "这张审批是撤销申请，或修改了另一张审批，不会自动生成单据，请换一张"}
	}
	result, err := Convert(ctx, req.Config, instance, NewBaseData(db, directory, target))
	if err != nil {
		return Trial{}, fmt.Errorf("try approval: %w", err)
	}
	trial := Trial{SerialNumber: instance.SerialNumber, Lines: result.Lines, Problems: result.Problems}
	if trial.Lines == nil {
		trial.Lines = []Line{}
	}
	if trial.Problems == nil {
		trial.Problems = []Problem{}
	}
	return trial, nil
}
