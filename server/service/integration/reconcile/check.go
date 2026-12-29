// Package reconcile compares, once a day, what the flows and syncs should have
// done with what is in Kingdee. It only reads the connected systems: whatever
// it finds is for a person to decide.
package reconcile

import (
	"context"
	"errors"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

// Kinds of differences. They are stored, do not change them.
const (
	NotHandled         = "not_handled"     // in the source, but no task or record
	TargetMissing      = "target_missing"  // done, but not in Kingdee
	TargetDisabled     = "target_disabled" // done, but switched off in Kingdee
	TargetRepeated     = "target_repeated"
	TargetEnabled      = "target_enabled" // switched off in the source only
	SourceUnknown      = "source_unknown" // Kingdee names a source object nobody knows
	AssignmentMissing  = "assignment_missing"
	AssignmentRepeated = "assignment_repeated"
)

// Grace is how long the source may be ahead of the flows.
const Grace = 2 * time.Hour

// maxPollAge leaves room for a flow that polls once a day.
const maxPollAge = 26 * time.Hour

// Check compares one kind of data.
type Check struct {
	Name, Title string // Name is stored
	// Active tells whether there is anything to compare. What is switched off
	// falls behind on purpose.
	Active func(db *gorm.DB) (bool, error)
	Run    func(ctx context.Context, s *Sources) (Result, error)
}

type Result struct {
	Compared    int
	Differences []Difference
}

func (r *Result) Add(bizKey, kind, detail string) {
	r.Differences = append(r.Differences, Difference{bizKey, kind, detail})
}

// Difference must not hold names or amounts.
type Difference struct{ BizKey, Kind, Detail string }

// problem is an error whose text is stored and shown.
type problem struct{ text string }

func (p problem) Error() string { return p.text }

// Problem explains to operators why a check cannot be done.
func Problem(text string) error { return problem{text} }

// Sources is what a check reads from. All checks of a run share the clients.
type Sources struct {
	DB  *gorm.DB
	Now time.Time

	kingdee *kingdee.HTTPClient
	feishu  *feishu.HTTPClient
}

func (s *Sources) Kingdee() (*kingdee.HTTPClient, error) {
	if s.kingdee == nil {
		client, _, err := integration.NewKingdeeClient(s.DB, 0)
		if err != nil {
			return nil, transport.WithClass(transport.ClassConnection, err)
		}
		s.kingdee = client
	}
	return s.kingdee, nil
}

func (s *Sources) Feishu() (*feishu.HTTPClient, error) {
	if s.feishu == nil {
		client, _, err := integration.NewFeishuClient(s.DB, 0)
		if err != nil {
			return nil, transport.WithClass(transport.ClassConnection, err)
		}
		s.feishu = client
	}
	return s.feishu, nil
}

// FlowEnabled is the Active of a check that belongs to a flow.
func FlowEnabled(flow string) func(db *gorm.DB) (bool, error) {
	return func(db *gorm.DB) (bool, error) {
		var count int64
		err := db.Model(&integrationModel.HubFlow{}).Where("flow = ? AND enabled = ?", flow, true).Count(&count).Error
		return count > 0, err
	}
}

// Polled returns until when the flow must have handled its source. It refuses
// to compare with a flow that has not caught up: everything new in the source
// would pass for forgotten.
func (s *Sources) Polled(flow string) (time.Time, error) {
	var row integrationModel.HubFlow
	if err := s.DB.Where("flow = ?", flow).First(&row).Error; err != nil {
		return time.Time{}, err
	}
	if row.LastPollStatus != integrationModel.HubPollSuccess || row.LastPollAt == nil || s.Now.Sub(*row.LastPollAt) > maxPollAge {
		return time.Time{}, Problem("这个流程最近没有拉取成功，请先在“流程任务”里处理")
	}
	if row.PendingRemovals > 0 {
		return time.Time{}, Problem("这个流程有停用等待确认，确认之前的数据不是最新的，请先在“流程任务”里处理")
	}
	return row.LastPollAt.Add(-Grace), nil
}

// TaskStatuses returns the status of every task of a flow by business key.
// Only a task that succeeded can differ: the others are on the task page.
func (s *Sources) TaskStatuses(flow string) (map[string]string, error) {
	var tasks []integrationModel.HubTask
	if err := s.DB.Select("biz_key", "status").Where("flow = ?", flow).Find(&tasks).Error; err != nil {
		return nil, err
	}
	statuses := make(map[string]string, len(tasks))
	for _, task := range tasks {
		statuses[task.BizKey] = task.Status
	}
	return statuses, nil
}

// explain returns the text to show for an error, and whether it leaves
// something out that only the service log may show.
func explain(err error) (text string, hidden bool) {
	var known problem
	var classified *transport.Error
	switch {
	case errors.As(err, &known):
		return known.text, false
	case errors.Is(err, context.DeadlineExceeded):
		return "对账时间太长，已停止", true
	case errors.As(err, &classified):
		return classified.Error(), err.Error() != classified.Error()
	}
	return "对账出错，详情请查看服务日志", true
}
