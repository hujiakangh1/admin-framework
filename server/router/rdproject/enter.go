package rdproject

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type RouterGroup struct{}

func (r *RouterGroup) InitRDProjectRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.RDProjectApiGroup.AdminApi
	read := privateGroup.Group("rd")
	write := privateGroup.Group("rd").Use(middleware.OperationRecord())
	read.GET("project/list", api.GetProjects)
	read.GET("project/detail", api.GetProject)
	write.POST("project", api.CreateProject)
	write.PUT("project", api.UpdateProject)
	write.PUT("project/members", api.SaveMembers)
	write.POST("project/status", api.SetStatus)
	write.POST("project/stage", api.SetStage)
	write.POST("project/treatment", api.SetTreatment)
	read.GET("person/list", api.GetPeople)
	write.POST("person", api.SavePeople)
	read.GET("benefit", api.GetBenefits)
	write.PUT("benefit", api.SaveBenefits)
	read.GET("timesheet/progress", api.GetProgress)
	read.GET("timesheet/reviewList", api.GetReviews)
	write.POST("timesheet/review", api.Review)
	read.GET("timesheet/month", api.GetMonth)
	write.POST("timesheet/lock", api.LockMonth)
	read.GET("timesheet/adjustments", api.GetAdjustments)
	write.POST("timesheet/adjustment", api.Adjust)
	read.GET("timesheet/export", api.Export)

	// The timesheet page has its own sign-in, not the one of the admin site.
	my := v1.ApiGroupApp.RDProjectApiGroup.MyApi
	public := publicGroup.Group("rd/my")
	public.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	public.GET("loginUrl", my.GetLoginURL)
	public.POST("login", my.SignIn)
	person := public.Group("", my.Auth)
	person.GET("week", my.GetWeek)
	person.PUT("week", my.SaveWeek)
	person.GET("reviewList", my.GetReviews)
	person.POST("review", my.Review)
}
