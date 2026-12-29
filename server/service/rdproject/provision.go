package rdproject

import "github.com/flipped-aurora/gin-vue-admin/server/model/system"

const apiGroup = "研发项目"

// APIs is the sole manifest for the admin APIs of this module.
var APIs = []system.SysApi{
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/project/list", Description: "获取研发项目列表"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/project/detail", Description: "获取研发项目详情和变更记录"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/project", Description: "登记研发项目"},
	{ApiGroup: apiGroup, Method: "PUT", Path: "/rd/project", Description: "修改研发项目"},
	{ApiGroup: apiGroup, Method: "PUT", Path: "/rd/project/members", Description: "修改研发项目成员"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/project/status", Description: "变更研发项目状态"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/project/stage", Description: "变更研发项目阶段"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/project/treatment", Description: "变更研发项目核算方式（财务）"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/person/list", Description: "获取研发人员"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/person", Description: "保存研发人员"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/benefit", Description: "获取受益部门"},
	{ApiGroup: apiGroup, Method: "PUT", Path: "/rd/benefit", Description: "修改受益部门"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/timesheet/progress", Description: "获取某一周的填报进度"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/timesheet/reviewList", Description: "获取待确认的工时"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/timesheet/review", Description: "确认或退回工时"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/timesheet/month", Description: "获取某个月的工时合计"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/timesheet/lock", Description: "锁定某个月的工时"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/timesheet/adjustments", Description: "获取工时调整"},
	{ApiGroup: apiGroup, Method: "POST", Path: "/rd/timesheet/adjustment", Description: "登记工时调整"},
	{ApiGroup: apiGroup, Method: "GET", Path: "/rd/timesheet/export", Description: "导出某个月的工时"},
}

// Menus is the sole manifest for navigation; the first entry is the parent of
// the rest.
var Menus = []system.SysBaseMenu{
	{MenuLevel: 0, ParentId: 0, Path: "rd", Name: "rd", Component: "view/routerHolder.vue", Sort: 3, Meta: system.Meta{Title: "研发项目", Icon: "cpu"}},
	{MenuLevel: 1, Path: "rdProjects", Name: "rdProjects", Component: "view/rd/projects/index.vue", Sort: 1, Meta: system.Meta{Title: "项目台账", Icon: "folder"}},
	{MenuLevel: 1, Path: "rdTimesheets", Name: "rdTimesheets", Component: "view/rd/timesheets/index.vue", Sort: 2, Meta: system.Meta{Title: "工时管理", Icon: "timer"}},
	{MenuLevel: 1, Path: "rdPeople", Name: "rdPeople", Component: "view/rd/people/index.vue", Sort: 3, Meta: system.Meta{Title: "人员和部门", Icon: "user"}},
}
