package initialize

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/notify"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/require"
)

type alertTransport func(*http.Request) (*http.Response, error)

func (f alertTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAlertTimerReportsProblems(t *testing.T) {
	db := useHubFlow(t, func(context.Context, *hub.Exec) error { return nil })
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAlertChannel{}, &integrationModel.HubAlertState{}, &integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}, &standardcost.Month{}, &integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingRecord{}))
	sent := 0
	previous := hubAlertClient
	hubAlertClient = &http.Client{Transport: alertTransport(func(r *http.Request) (*http.Response, error) {
		sent++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":0}`)), Request: r}, nil
	})}
	t.Cleanup(func() { hubAlertClient = previous })
	option := []cron.Option{cron.WithSeconds()}
	registerHubAlerts(option)
	registerHubAlerts(option)
	_, registered := global.GVA_Timer.FindTask(hubAlertCron, "集成平台异常提醒")
	require.True(t, registered)

	hubAlertTick(time.Now()) // no database yet
	_, err := notify.NewService(db, nil).Save(notify.Input{Enabled: true, Webhook: "https://open.feishu.cn/open-apis/bot/v2/hook/a"})
	require.NoError(t, err)
	require.NoError(t, db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Update("failed_polls", 5).Error)
	global.GVA_DB = db
	hubAlertTick(time.Now())
	require.Equal(t, 1, sent)
}
