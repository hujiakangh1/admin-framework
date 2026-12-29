package notify

import (
	"fmt"
	"slices"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"gorm.io/gorm"
)

const (
	// blipDelay keeps a short loss of connection quiet: a held flow tries
	// again after five minutes.
	blipDelay = 10 * time.Minute
	// failedOften is when a sync record is no longer retried automatically, see
	// ListDueRetryRecords.
	failedOften = 5
)

type checkState int

const (
	stateOK checkState = iota
	stateProblem
	stateUnknown // leaves everything as it is
)

// check is one thing that is watched. What is switched off has no check.
type check struct {
	key       string // stored, do not change
	state     checkState
	text      string        // the problem
	recovered string        // empty: its end is not worth a message
	delay     time.Duration // how long it must last to be reported
}

// The texts go to a group, so they hold names of flows and numbers only.
func collect(db *gorm.DB, flows []hub.Flow, now time.Time) ([]check, error) {
	overview, err := hub.NewAdmin(db, flows).Overview(now)
	if err != nil {
		return nil, err
	}
	var checks []check
	for _, flow := range overview.Flows {
		checks = append(checks, flowChecks(flow)...)
	}
	if usage := overview.Usage; usage != nil {
		c := check{key: "usage", text: fmt.Sprintf("金蝶今天已调用 %d 次，达到每日上限 %d 次的 70%%", usage.Calls, usage.Limit)}
		if usage.Warning {
			c.state = stateProblem
		}
		checks = append(checks, c)
	}
	sync, err := syncChecks(db)
	if err != nil {
		return nil, err
	}
	reconciled, err := reconcileChecks(db)
	if err != nil {
		return nil, err
	}
	cost, err := costCheck(db)
	return slices.Concat(checks, sync, reconciled, cost), err
}

// costCheck asks for the reasons of large cost differences.
func costCheck(db *gorm.DB) ([]check, error) {
	var months []standardcost.Month
	if err := db.Where("closed_at IS NULL").Find(&months).Error; err != nil || len(months) == 0 {
		return nil, err
	}
	pending := 0
	for _, month := range months {
		pending += month.Pending
	}
	c := check{key: "cost:pending", recovered: "标准成本对比：差异的原因都已填写"}
	if pending > 0 {
		c.state, c.text = stateProblem, fmt.Sprintf("标准成本对比：有 %d 条差异待填写原因", pending)
	}
	return []check{c}, nil
}

// reconcileChecks watches the daily comparison with Kingdee.
func reconcileChecks(db *gorm.DB) ([]check, error) {
	var daily, open, failed int64
	err := db.Model(&integrationModel.HubReconcileSetting{}).Where("enabled = ?", true).Count(&daily).Error
	if err != nil || daily == 0 {
		return nil, err
	}
	if err := db.Model(&integrationModel.HubReconcileItem{}).Where("status = ?", integrationModel.ReconcileItemOpen).Count(&open).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&integrationModel.HubReconcileCheck{}).Where("status = ?", integrationModel.ReconcileCheckFailed).Count(&failed).Error; err != nil {
		return nil, err
	}
	differences := check{key: "reconcile:items", recovered: "每日对账：没有待处理的差异了"}
	if open > 0 {
		differences.state, differences.text = stateProblem, fmt.Sprintf("每日对账：有 %d 条差异待处理", open)
	}
	unfinished := check{key: "reconcile:failed", recovered: "每日对账：恢复正常"}
	if failed > 0 {
		unfinished.state, unfinished.text = stateProblem, fmt.Sprintf("每日对账：有 %d 个项目没有完成", failed)
	}
	return []check{differences, unfinished}, nil
}

func flowChecks(flow hub.FlowView) []check {
	alerts := map[string]string{}
	for _, alert := range flow.Alerts {
		alerts[alert.Code] = alert.Message
	}
	build := func(name, recovered string, codes ...string) check {
		c := check{key: "flow:" + flow.Flow + ":" + name, recovered: flow.Title + "：" + recovered}
		for _, code := range codes {
			if message, found := alerts[code]; found {
				c.state, c.text = stateProblem, flow.Title+"："+message
				break
			}
		}
		return c
	}
	checks := []check{build("manual", "待人工的任务已处理", hub.AlertManualOverdue)}
	if !flow.Enabled {
		return checks
	}
	// One broken connection causes all three of these.
	poll := build("poll", "连接和拉取恢复正常", hub.AlertPollFailing, hub.AlertPollStale)
	if _, held := alerts[hub.AlertHeld]; held && poll.state == stateOK {
		// The alert's own text quotes the remote system.
		poll.state, poll.text, poll.delay = stateProblem, flow.Title+"：连接有问题，流程已暂停", blipDelay
	}
	return append(checks, poll,
		build("removals", "等待确认的停用已处理", hub.AlertRemovalsPending),
		build("waiting", "没有等待超过 24 小时的任务了", hub.AlertWaitingLong),
	)
}

var syncTitles = map[string]string{
	integrationModel.SyncTypeSalesOrderLingxingToKingdee: "销售订单",
	integrationModel.SyncTypeWarehouseKingdeeToLingxing:  "仓库",
	integrationModel.SyncTypeMaterialKingdeeToLingxing:   "物料",
}

// syncChecks watches the automatic Kingdee and Lingxing syncs. Records that
// keep failing are counted instead of runs that partly failed, because the
// runs in between succeed.
func syncChecks(db *gorm.DB) ([]check, error) {
	var plans []integrationModel.KingdeeLingxingSchedule
	if err := db.Where("enabled = ?", true).Order("id").Find(&plans).Error; err != nil || len(plans) == 0 {
		return nil, err
	}
	var checks []check
	for _, plan := range plans {
		name, found := syncTitles[plan.ScheduleType]
		if !found {
			continue // the retry plan: its failures are the records below
		}
		title := "金蝶与领星同步（" + name + "）"
		c := check{key: "sync:" + plan.ScheduleType, recovered: title + "：恢复正常", delay: blipDelay}
		switch plan.LastStatus {
		case integrationModel.ScheduleStatusFailed:
			c.state, c.text = stateProblem, title+"：自动同步失败"
		case integrationModel.ScheduleStatusSkippedNotConfigured:
			c.state, c.text = stateProblem, title+"：没有可用的连接，自动同步没有运行"
		case integrationModel.ScheduleStatusSkippedRunning:
			c.state = stateUnknown
		}
		checks = append(checks, c)
	}
	var failed int64
	err := db.Model(&integrationModel.KingdeeLingxingRecord{}).
		Where("status IN ? AND retry_count >= ?", []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}, failedOften).
		Count(&failed).Error
	records := check{key: "sync:records", recovered: "金蝶与领星同步：失败的记录已处理"}
	if failed > 0 {
		records.state, records.text = stateProblem, fmt.Sprintf("金蝶与领星同步：%d 条记录已失败 %d 次，不再自动重试", failed, failedOften)
	}
	return append(checks, records), err
}
