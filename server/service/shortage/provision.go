package shortage

import "github.com/flipped-aurora/gin-vue-admin/server/model/system"

const apiGroup = "缺料分析"

// APIs is the sole manifest for the APIs of this module.
var APIs = []system.SysApi{
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/list", Description: "获取缺料清单"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/detail", Description: "获取一条缺料的分配过程和依据"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/supply", Description: "获取物料的库存、采购和计划订单"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/changes", Description: "获取工程变更"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/material", Description: "获取物料参数和到货记录"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/shortage/asks", Description: "获取自己的提问记录"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/shortage/refresh", Description: "重新读取缺料分析的数据"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/shortage/ask", Description: "提问缺料情况和原因"},
}

// Menus is the sole manifest for navigation.
var Menus = []system.SysBaseMenu{
	{MenuLevel: 0, ParentId: 0, Path: "production", Name: "production", Component: "view/routerHolder.vue", Sort: 3, Meta: system.Meta{Title: "生产计划", Icon: "calendar"}},
	{MenuLevel: 1, Path: "productionShortage", Name: "productionShortage", Component: "view/production/shortage/index.vue", Sort: 1, Meta: system.Meta{Title: "缺料分析", Icon: "warning"}},
}
