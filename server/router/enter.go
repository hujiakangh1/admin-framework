package router

import (
	"github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/router/example"
	"github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/router/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/router/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/router/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/router/system"
)

var RouterGroupApp = new(RouterGroup)

type RouterGroup struct {
	System       system.RouterGroup
	Blog         blog.RouterGroup
	Example      example.RouterGroup
	Integration  integration.RouterGroup
	RDProject    rdproject.RouterGroup
	StandardCost standardcost.RouterGroup
	Shortage     shortage.RouterGroup
}
