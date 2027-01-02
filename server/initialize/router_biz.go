package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/router"
	"github.com/gin-gonic/gin"
)

// holder preserves compatibility with existing optional business plugin wiring.
func holder(routers ...*gin.RouterGroup) {
	_ = routers
	_ = router.RouterGroupApp
}

func initBizRouter(privateGroup, publicGroup *gin.RouterGroup) {
	router.RouterGroupApp.Integration.InitKingdeeLingxingRouter(privateGroup)
	router.RouterGroupApp.Integration.InitHubRouter(privateGroup)
	router.RouterGroupApp.Integration.InitApprovalRouter(privateGroup)
	router.RouterGroupApp.Integration.InitAlertRouter(privateGroup)
	router.RouterGroupApp.Integration.InitReconcileRouter(privateGroup)
	router.RouterGroupApp.Blog.InitBlogRouter(privateGroup, publicGroup)
	router.RouterGroupApp.RDProject.InitRDProjectRouter(privateGroup, publicGroup)
	router.RouterGroupApp.StandardCost.InitStandardCostRouter(privateGroup)
	router.RouterGroupApp.Shortage.InitShortageRouter(privateGroup)

}
