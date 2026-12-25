package hub

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Names of the manual actions.
const (
	ActionRetry   = "retry"   // continue with the current step
	ActionRestart = "restart" // start over with the first step
	ActionIgnore  = "ignore"  // give up, with a reason
)

const (
	maxActionTasks  = 100
	defaultPageSize = 10
	maxPageSize     = 100
	detailLogs      = 100
)

// ErrInvalidAction marks a rejected action. Its text is shown to operators.
var ErrInvalidAction = errors.New("操作参数错误")

// Admin is what operators see and do. It never returns source data.
type Admin struct {
	db    *gorm.DB
	flows []Flow
}

func NewAdmin(db *gorm.DB, flows []Flow) *Admin { return &Admin{db: db, flows: flows} }

type Overview struct {
	Flows     []FlowView `json:"flows"`
	Intervals []int      `json:"intervals"` // polling intervals to choose from, in minutes
	Usage     *UsageView `json:"usage"`     // nil without a default Kingdee connection
}

type FlowView struct {
	integrationModel.HubFlow
	Title  string           `json:"title"`
	Polls  bool             `json:"polls"`
	Steps  []StepView       `json:"steps"`
	Counts map[string]int64 `json:"counts"`
	Alerts []Alert          `json:"alerts"`
	// PendingItems lists the first objects of PendingRemovals.
	PendingItems []HeldItem `json:"pendingItems"`
}

func (a *Admin) Overview(now time.Time) (Overview, error) {
	overview := Overview{Flows: make([]FlowView, 0, len(a.flows)), Intervals: integrationModel.ScheduleIntervals}
	var counts []struct {
		Flow, Status string
		Total        int64
	}
	if err := a.db.Model(&integrationModel.HubTask{}).Select("flow, status, COUNT(*) AS total").Group("flow, status").Scan(&counts).Error; err != nil {
		return Overview{}, err
	}
	for _, flow := range a.flows {
		row, found, err := findFlow(a.db, flow.Name)
		if err != nil {
			return Overview{}, err
		}
		if !found {
			row = newFlowRow(flow)
		}
		view := FlowView{HubFlow: row, Title: flow.Title, Polls: flow.Poll != nil, Steps: stepViews(flow), Counts: map[string]int64{}, PendingItems: heldItems(row)}
		view.PendingItems = view.PendingItems[:min(shownHeldItems, len(view.PendingItems))]
		for _, status := range integrationModel.HubStatuses {
			view.Counts[status] = 0
		}
		for _, count := range counts {
			if count.Flow == flow.Name {
				view.Counts[count.Status] = count.Total
			}
		}
		if view.Alerts, err = flowAlerts(a.db, view, now); err != nil {
			return Overview{}, err
		}
		overview.Flows = append(overview.Flows, view)
	}
	var err error
	overview.Usage, err = usageView(a.db, now)
	return overview, err
}

// TaskFilter selects tasks; empty fields match everything.
type TaskFilter struct {
	Flow, Status string
	BizKey       string // beginning of the key
	ErrorCode    string
	Page         int
	PageSize     int
}

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (a *Admin) ListTasks(filter TaskFilter) (list []integrationModel.HubTask, total int64, err error) {
	query := a.db.Model(&integrationModel.HubTask{})
	for column, value := range map[string]string{"flow": filter.Flow, "status": filter.Status, "last_error_code": filter.ErrorCode} {
		if value != "" {
			query = query.Where(column+" = ?", value)
		}
	}
	if filter.BizKey != "" {
		query = query.Where("biz_key LIKE ? ESCAPE '!'", likeEscaper.Replace(filter.BizKey)+"%")
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	size := filter.PageSize
	if size <= 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)
	list = []integrationModel.HubTask{}
	err = query.Omit("payload_encrypted").Order("updated_at DESC, id DESC").
		Offset((max(filter.Page, 1) - 1) * size).Limit(size).Find(&list).Error
	return list, total, err
}

type StepView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

type TaskDetail struct {
	Task  integrationModel.HubTask      `json:"task"`
	Steps []StepView                    `json:"steps"`
	Logs  []integrationModel.HubTaskLog `json:"logs"` // newest first
	Links []integrationModel.HubDocLink `json:"links"`
	// Operators names the people in Logs by user ID.
	Operators map[uint]string `json:"operators"`
}

func stepViews(flow Flow) []StepView {
	views := make([]StepView, 0, len(flow.Steps))
	for _, step := range flow.Steps {
		views = append(views, StepView{Name: step.Name, Title: step.Title})
	}
	return views
}

// Task returns gorm.ErrRecordNotFound for an unknown id.
func (a *Admin) Task(id uint) (TaskDetail, error) {
	detail := TaskDetail{Steps: []StepView{}, Logs: []integrationModel.HubTaskLog{}, Links: []integrationModel.HubDocLink{}}
	if err := a.db.Omit("payload_encrypted").Where("id = ?", id).First(&detail.Task).Error; err != nil {
		return TaskDetail{}, err
	}
	if flow, err := flowByName(a.flows, detail.Task.Flow); err == nil {
		detail.Steps = stepViews(flow)
	}
	if err := a.db.Where("task_id = ?", id).Order("id DESC").Limit(detailLogs).Find(&detail.Logs).Error; err != nil {
		return TaskDetail{}, err
	}
	if err := a.db.Where("task_id = ?", id).Order("id").Find(&detail.Links).Error; err != nil {
		return TaskDetail{}, err
	}
	var err error
	detail.Operators, err = a.operators(detail.Logs)
	return detail, err
}

// operators includes deleted users, who still appear in old logs.
func (a *Admin) operators(logs []integrationModel.HubTaskLog) (map[uint]string, error) {
	names := map[uint]string{}
	var ids []uint
	for _, log := range logs {
		if log.OperatorID != 0 && !slices.Contains(ids, log.OperatorID) {
			ids = append(ids, log.OperatorID)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}
	var users []system.SysUser
	if err := a.db.Unscoped().Select("id", "nick_name").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	for _, user := range users {
		names[user.ID] = user.NickName
	}
	return names, nil
}

// Action is applied to tasks that wait for a person.
type Action struct {
	Name       string
	IDs        []uint
	Reason     string // required to ignore
	OperatorID uint
}

type ActionResult struct {
	Done    int           `json:"done"`
	Skipped []SkippedTask `json:"skipped"`
}

type SkippedTask struct {
	ID     uint   `json:"id"`
	Reason string `json:"reason"`
}

// Act handles every task on its own, so one that cannot be changed does not
// stop the others.
func (a *Admin) Act(in Action, now time.Time) (ActionResult, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case !slices.Contains([]string{ActionRetry, ActionRestart, ActionIgnore}, in.Name):
		return ActionResult{}, fmt.Errorf("%w：不支持的操作", ErrInvalidAction)
	case len(in.IDs) == 0 || len(in.IDs) > maxActionTasks:
		return ActionResult{}, fmt.Errorf("%w：一次只能处理 1 到 %d 个任务", ErrInvalidAction, maxActionTasks)
	case in.Name == ActionIgnore && in.Reason == "":
		return ActionResult{}, fmt.Errorf("%w：请填写忽略原因", ErrInvalidAction)
	}
	result := ActionResult{Skipped: []SkippedTask{}}
	seen := map[uint]bool{}
	for _, id := range in.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		skipped, err := a.actOn(id, in, storedTime(now))
		if err != nil {
			zap.L().Error("流程任务人工操作保存失败", zap.Uint("taskId", id), zap.Error(err))
			skipped = "保存失败，请稍后重试"
		}
		if skipped != "" {
			result.Skipped = append(result.Skipped, SkippedTask{ID: id, Reason: skipped})
			continue
		}
		result.Done++
	}
	return result, nil
}

var actionLabels = map[string]string{ActionRetry: "人工重试，从当前步骤继续", ActionRestart: "人工重试，从第一步重来", ActionIgnore: "人工忽略"}

// actOn returns why the task was left alone, if it was.
func (a *Admin) actOn(id uint, in Action, now time.Time) (skipped string, err error) {
	err = a.db.Transaction(func(tx *gorm.DB) error {
		var tasks []integrationModel.HubTask
		if err := tx.Omit("payload_encrypted").Where("id = ?", id).Limit(1).Find(&tasks).Error; err != nil {
			return err
		}
		if len(tasks) == 0 {
			skipped = "任务不存在"
			return nil
		}
		task := tasks[0]
		var updates map[string]any
		target := tx.Model(&integrationModel.HubTask{}).Where("id = ?", id)
		if in.Name == ActionIgnore {
			updates = map[string]any{"status": integrationModel.HubStatusIgnored, "payload_encrypted": "", "manual_since": nil, "waiting_since": nil}
			// What a task waits for may never happen.
			target = target.Where("status = ? OR (status = ? AND waiting_since IS NOT NULL)", integrationModel.HubStatusManual, integrationModel.HubStatusRetrying)
		} else {
			flow, err := flowByName(a.flows, task.Flow)
			if err != nil {
				skipped = "流程已不存在，只能忽略"
				return nil
			}
			updates = restartUpdates(flow, now)
			if in.Name == ActionRetry {
				delete(updates, "step")
			}
			target = target.Where("status = ?", integrationModel.HubStatusManual)
		}
		result := target.Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			skipped = "任务不是待人工状态"
			return nil
		}
		message := actionLabels[in.Name]
		if in.Reason != "" {
			message += "：" + in.Reason
		}
		return saveLog(tx, task, logEntry{step: task.Step, result: integrationModel.HubResultOperator, message: message}, in.OperatorID)
	})
	return skipped, err
}
