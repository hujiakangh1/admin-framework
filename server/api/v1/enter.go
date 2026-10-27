package v1

import (
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/example"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
)

var ApiGroupApp = new(ApiGroup)

type ApiGroup struct {
	BlogApiGroup        blog.ApiGroup
	SystemApiGroup      system.ApiGroup
	ExampleApiGroup     example.ApiGroup
	IntegrationApiGroup integration.ApiGroup
}
