package standardcost

import "github.com/flipped-aurora/gin-vue-admin/server/model/system"

const apiGroup = "成本管理"

// APIs is the sole manifest for the APIs of this module.
var APIs = []system.SysApi{
	{ApiGroup: apiGroup, Method: "GET", Path: "/cost/month", Description: "获取某个月的成本差异"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/cost/product", Description: "获取产品的材料和工时明细"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/cost/template", Description: "下载成本数据模板"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/cost/import", Description: "上传某个月的成本数据"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/cost/note", Description: "填写成本差异的原因"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/cost/close", Description: "完成某个月的成本对比"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/cost/reopen", Description: "重新打开某个月的成本对比"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/cost/limits", Description: "获取要写原因的界限"},
	{ApiGroup: apiGroup, Method: "PUT", Path: "/cost/limits", Description: "修改要写原因的界限"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/cost/export", Description: "导出某个月的成本差异"},
}

// Menus is the sole manifest for navigation; the first entry is the parent of
// the rest.
var Menus = []system.SysBaseMenu{
	{MenuLevel: 0, ParentId: 0, Path: "cost", Name: "cost", Component: "view/routerHolder.vue", Sort: 3, Meta: system.Meta{Title: "成本管理", Icon: "money"}},
	{MenuLevel: 1, Path: "costVariance", Name: "costVariance", Component: "view/cost/variance/index.vue", Sort: 1, Meta: system.Meta{Title: "标准成本对比", Icon: "data-analysis"}},
}
