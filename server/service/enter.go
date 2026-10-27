package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/system"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	BlogServiceGroup        blog.ServiceGroup
	SystemServiceGroup      system.ServiceGroup
	ExampleServiceGroup     example.ServiceGroup
	IntegrationServiceGroup integration.ServiceGroup
}
