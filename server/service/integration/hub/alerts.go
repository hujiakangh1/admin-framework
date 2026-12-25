package hub

import (
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Alert codes.
const (
	AlertManualOverdue = "manual_overdue"
	AlertPollFailing   = "poll_failing"
	AlertPollStale     = "poll_stale"
	AlertHeld          = "held"
	AlertWaitingLong   = "waiting_long"
	// AlertRemovalsPending means a whole snapshot waits for approval.
	AlertRemovalsPending = "removals_pending"
)

const (
	manualOverdueAfter  = 4 * time.Hour
	failingPolls        = 5
	stalePollIntervals  = 2
	usageWarningPercent = 70
)

type Alert struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type UsageView struct {
	Calls   int64 `json:"calls"`
	Limit   int64 `json:"limit"`
	Warning bool  `json:"warning"`
}

// flowAlerts lists what needs attention. A flow that is off only reports tasks
// that are waiting for a person.
func flowAlerts(db *gorm.DB, view FlowView, now time.Time) ([]Alert, error) {
	alerts := []Alert{}
	var overdue int64
	err := db.Model(&integrationModel.HubTask{}).
		Where("flow = ? AND status = ? AND manual_since < ?", view.Flow, integrationModel.HubStatusManual, storedTime(now.Add(-manualOverdueAfter))).
		Count(&overdue).Error
	if err != nil {
		return nil, err
	}
	if overdue > 0 {
		alerts = append(alerts, Alert{AlertManualOverdue, fmt.Sprintf("%d 个任务待人工处理超过 4 小时", overdue)})
	}
	if !view.Enabled {
		return alerts, nil
	}
	if view.Polls && view.FailedPolls >= failingPolls {
		alerts = append(alerts, Alert{AlertPollFailing, fmt.Sprintf("连续 %d 次拉取失败", view.FailedPolls)})
	}
	stale := time.Duration(stalePollIntervals*view.IntervalMinutes) * time.Minute
	if view.Polls && view.PollOKAt != nil && now.Sub(*view.PollOKAt) > stale {
		alerts = append(alerts, Alert{AlertPollStale, fmt.Sprintf("自 %s 起没有拉取成功", chinaMinute(*view.PollOKAt))})
	}
	if view.PendingRemovals > 0 {
		alerts = append(alerts, Alert{AlertRemovalsPending, fmt.Sprintf("有 %d 个停用或缺失等待确认，这批数据还没有处理", view.PendingRemovals)})
	}
	if onHold(view.HubFlow, now) {
		alerts = append(alerts, Alert{AlertHeld, fmt.Sprintf("连接有问题，暂停到 %s：%s", chinaMinute(*view.HoldUntil), view.HoldReason)})
	}
	waiting, err := waitingAlert(db, view.Flow, now)
	return append(alerts, waiting...), err
}

func chinaMinute(t time.Time) string { return t.In(transport.ChinaTime).Format("01-02 15:04") }

func usageView(db *gorm.DB, now time.Time) (*UsageView, error) {
	config, err := integration.NewKingdeeLingxingConfigService(db, nil, nil, nil).GetDefaultConfig(integrationModel.SystemTypeKingdee)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	calls, err := integration.APIUsage(db, config.ID, now)
	if err != nil {
		return nil, err
	}
	// Options that cannot be read leave the default limit.
	options, _ := transport.ParseOptions(config.SystemType, config.ExtraConfigJSON)
	limit := int64(options.EffectiveDailyCallLimit())
	return &UsageView{Calls: calls, Limit: limit, Warning: calls*100 >= limit*usageWarningPercent}, nil
}

// logAlerts repeats the overview's alerts in the service log.
func (r *Runner) logAlerts(now time.Time) {
	overview, err := NewAdmin(r.db, r.flows).Overview(now)
	if err != nil {
		r.logger.Error("集成平台提醒检查失败", zap.Error(err))
		return
	}
	for _, view := range overview.Flows {
		for _, alert := range view.Alerts {
			r.logger.Warn("集成平台提醒", zap.String("flow", view.Flow), zap.String("code", alert.Code), zap.String("message", alert.Message))
		}
	}
	if usage := overview.Usage; usage != nil && usage.Warning {
		r.logger.Warn("集成平台提醒", zap.String("code", "usage"), zap.Int64("calls", usage.Calls), zap.Int64("limit", usage.Limit))
	}
}
