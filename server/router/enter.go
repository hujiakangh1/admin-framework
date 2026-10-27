package router

import (
	"github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/router/example"
	"github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/router/system"
)

var RouterGroupApp = new(RouterGroup)

type RouterGroup struct {
	Blog        blog.RouterGroup
	System      system.RouterGroup
	Example     example.RouterGroup
	Integration integration.RouterGroup
}
