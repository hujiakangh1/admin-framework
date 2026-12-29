package integration_test

import (
	"sort"
	"testing"

	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestIntegrationAPIsMatchRegisteredRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	(&integrationRouter.KingdeeLingxingRouter{}).InitKingdeeLingxingRouter(engine.Group(""))
	(&integrationRouter.HubRouter{}).InitHubRouter(engine.Group(""))
	(&integrationRouter.ApprovalRouter{}).InitApprovalRouter(engine.Group(""))
	(&integrationRouter.AlertRouter{}).InitAlertRouter(engine.Group(""))
	(&integrationRouter.ReconcileRouter{}).InitReconcileRouter(engine.Group(""))

	var registered, provisioned []string
	for _, route := range engine.Routes() {
		registered = append(registered, route.Method+" "+route.Path)
	}
	for _, api := range integrationService.IntegrationAPIs {
		provisioned = append(provisioned, api.Method+" "+api.Path)
	}
	sort.Strings(registered)
	sort.Strings(provisioned)
	require.Equal(t, registered, provisioned)
}
