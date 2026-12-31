package v1

import (
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/example"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
)

var ApiGroupApp = new(ApiGroup)

type ApiGroup struct {
	SystemApiGroup       system.ApiGroup
	BlogApiGroup         blog.ApiGroup
	ExampleApiGroup      example.ApiGroup
	IntegrationApiGroup  integration.ApiGroup
	RDProjectApiGroup    rdproject.ApiGroup
	StandardCostApiGroup standardcost.ApiGroup
	ShortageApiGroup     shortage.ApiGroup
}
