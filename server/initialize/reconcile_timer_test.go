package initialize

import (
	"context"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReconcileTimer(t *testing.T) {
	db := useHubFlow(t, func(context.Context, *hub.Exec) error { return nil })
	require.NoError(t, db.AutoMigrate(&integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}))
	runs := 0
	previous := reconcileChecks
	reconcileChecks = func() []reconcile.Check {
		return []reconcile.Check{{Name: "c", Active: func(*gorm.DB) (bool, error) { return true, nil }, Run: func(context.Context, *reconcile.Sources) (reconcile.Result, error) {
			runs++
			return reconcile.Result{}, nil
		}}}
	}
	t.Cleanup(func() { reconcileChecks = previous })
	option := []cron.Option{cron.WithSeconds()}
	registerReconcile(option)
	registerReconcile(option)
	_, registered := global.GVA_Timer.FindTask(reconcileCron, "集成平台每日对账")
	require.True(t, registered)

	reconcileTick(time.Now()) // no database yet
	require.NoError(t, reconcile.NewService(db, nil, global.GVA_LOG).Request(time.Now()))
	global.GVA_DB = db
	reconcileTick(time.Now())
	reconcileTick(time.Now())
	require.Equal(t, 1, runs)
}
