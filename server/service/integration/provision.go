package integration

import (
	"context"
	"errors"
	"strconv"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemService "github.com/flipped-aurora/gin-vue-admin/server/service/system"
	"gorm.io/gorm"
)

const (
	integrationAPIGroup = "系统集成"
	integrationRoute    = "/integration/kingdeeLingxing"
	hubRoute            = "/integration/hub"
	approvalRoute       = "/integration/approval"
	alertRoute          = "/integration/alert"
	reconcileRoute      = "/integration/reconcile"
)

// IntegrationAPIs is the sole manifest for integration API metadata.
var IntegrationAPIs = []system.SysApi{
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/config", Description: "新建集成连接配置"},
	{ApiGroup: integrationAPIGroup, Method: "PUT", Path: integrationRoute + "/config", Description: "编辑集成连接配置"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/configList", Description: "获取集成连接配置列表"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/config/setDefault", Description: "设置默认集成连接"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/config/testConnection", Description: "测试集成连接认证"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/mapping", Description: "保存基础资料映射"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/mappingList", Description: "获取基础资料映射列表"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/sync/salesOrder/run", Description: "手动同步销售订单"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/sync/warehouse/run", Description: "手动同步仓库"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/sync/material/run", Description: "手动同步物料"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: integrationRoute + "/sync/retry", Description: "重试失败的同步记录"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/sync/logList", Description: "获取同步运行日志"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/sync/recordList", Description: "获取同步记录列表"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/sync/record", Description: "获取同步记录详情"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: integrationRoute + "/sync/scheduleList", Description: "获取自动同步计划"},
	{ApiGroup: integrationAPIGroup, Method: "PUT", Path: integrationRoute + "/sync/schedule", Description: "修改自动同步计划"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: hubRoute + "/flowList", Description: "获取集成流程列表"},
	{ApiGroup: integrationAPIGroup, Method: "PUT", Path: hubRoute + "/flow", Description: "修改集成流程开关和频率"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: hubRoute + "/flow/run", Description: "立即拉取集成流程"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: hubRoute + "/flow/approve", Description: "确认集成流程的批量停用"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: hubRoute + "/taskList", Description: "获取流程任务列表"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: hubRoute + "/task", Description: "获取流程任务详情"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: hubRoute + "/task/action", Description: "重试或忽略流程任务"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: approvalRoute + "/formList", Description: "获取审批表单列表"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: approvalRoute + "/form", Description: "保存审批表单"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: approvalRoute + "/form/enabled", Description: "启用或停用审批表单（启用后会自动生成金蝶单据）"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: approvalRoute + "/definition", Description: "读取飞书审批表单的栏位"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: approvalRoute + "/recent", Description: "获取最近通过的审批"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: approvalRoute + "/trial", Description: "试算审批表单（能看到审批内容）"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: alertRoute + "/setting", Description: "获取群提醒设置"},
	{ApiGroup: integrationAPIGroup, Method: "PUT", Path: alertRoute + "/setting", Description: "修改群提醒设置"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: alertRoute + "/test", Description: "发送群提醒测试消息"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: reconcileRoute + "/overview", Description: "获取每日对账的设置和结果"},
	{ApiGroup: integrationAPIGroup, Method: "PUT", Path: reconcileRoute + "/setting", Description: "修改每日对账的开关和时间"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: reconcileRoute + "/run", Description: "立即对账"},
	{ApiGroup: integrationAPIGroup, Method: "GET", Path: reconcileRoute + "/itemList", Description: "获取对账差异列表"},
	{ApiGroup: integrationAPIGroup, Method: "POST", Path: reconcileRoute + "/item/action", Description: "忽略或恢复对账差异"},
}

// IntegrationMenus is the sole manifest for integration navigation; the first
// entry is the parent of the rest.
var IntegrationMenus = []system.SysBaseMenu{
	{MenuLevel: 0, ParentId: 0, Path: "integration", Name: "integration", Component: "view/routerHolder.vue", Sort: 2, Meta: system.Meta{Title: "系统集成", Icon: "connection"}},
	{MenuLevel: 1, Path: "connections", Name: "integrationConnections", Component: "view/integration/connections/index.vue", Sort: 1, Meta: system.Meta{Title: "连接配置", Icon: "link"}},
	{MenuLevel: 1, Path: "mappings", Name: "integrationMappings", Component: "view/integration/mappings/index.vue", Sort: 2, Meta: system.Meta{Title: "基础资料映射", Icon: "switch"}},
	{MenuLevel: 1, Path: "sync", Name: "integrationSync", Component: "view/integration/sync/index.vue", Sort: 3, Meta: system.Meta{Title: "同步中心", Icon: "refresh"}},
	{MenuLevel: 1, Path: "hub", Name: "integrationHub", Component: "view/integration/hub/index.vue", Sort: 4, Meta: system.Meta{Title: "流程任务", Icon: "tickets"}},
	{MenuLevel: 1, Path: "approvals", Name: "integrationApprovals", Component: "view/integration/approvals/index.vue", Sort: 5, Meta: system.Meta{Title: "审批表单", Icon: "document-checked"}},
	{MenuLevel: 1, Path: "reconcile", Name: "integrationReconcile", Component: "view/integration/reconcile/index.vue", Sort: 6, Meta: system.Meta{Title: "每日对账", Icon: "finished"}},
}

// IntegrationPolicies returns the access rules for one authority.
func IntegrationPolicies(authorityID uint) []gormadapter.CasbinRule {
	return AccessPolicies(authorityID, IntegrationAPIs)
}

// AccessPolicies lets one authority call these APIs.
func AccessPolicies(authorityID uint, apis []system.SysApi) []gormadapter.CasbinRule {
	authority := strconv.Itoa(int(authorityID))
	policies := make([]gormadapter.CasbinRule, 0, len(apis))
	for _, api := range apis {
		policies = append(policies, gormadapter.CasbinRule{Ptype: "p", V0: authority, V1: api.Path, V2: api.Method})
	}
	return policies
}

// Provisioner appends the APIs, menus and policies of one module to an existing
// deployment without touching any other access.
type Provisioner struct {
	apis         []system.SysApi
	menus        []system.SysBaseMenu
	db           *gorm.DB
	authorityID  uint
	reloadCasbin func() error
}

func NewProvisioner(db *gorm.DB, authorityID uint) *Provisioner {
	return NewAccessProvisioner(db, authorityID, IntegrationAPIs, IntegrationMenus)
}

// NewAccessProvisioner is for another module; the first menu is the parent of
// the rest.
func NewAccessProvisioner(db *gorm.DB, authorityID uint, apis []system.SysApi, menus []system.SysBaseMenu) *Provisioner {
	return &Provisioner{apis: apis, menus: menus, db: db, authorityID: authorityID, reloadCasbin: systemService.CasbinServiceApp.FreshCasbin}
}

// SetPolicyReloader lets one-shot commands skip refreshing a serving enforcer.
func (p *Provisioner) SetPolicyReloader(reload func() error) { p.reloadCasbin = reload }

// Apply is idempotent.
func (p *Provisioner) Apply(ctx context.Context) error {
	if p.authorityID == 0 {
		return errors.New("integration provisioner requires a non-zero authority ID")
	}
	if p.db == nil {
		return errors.New("integration provisioner requires a database")
	}
	policyChanged := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := upsertIntegrationAPIs(tx, p.apis); err != nil {
			return err
		}
		if err := upsertIntegrationMenus(tx, p.authorityID, p.menus); err != nil {
			return err
		}
		changed, err := appendIntegrationPolicies(tx, AccessPolicies(p.authorityID, p.apis))
		policyChanged = changed
		return err
	})
	if err != nil {
		return err
	}
	if policyChanged && p.reloadCasbin != nil {
		return p.reloadCasbin()
	}
	return nil
}

func upsertIntegrationAPIs(tx *gorm.DB, apis []system.SysApi) error {
	for _, desired := range apis {
		var existing system.SysApi
		err := tx.Where("method = ? AND path = ?", desired.Method, desired.Path).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&desired).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		case existing.ApiGroup != desired.ApiGroup || existing.Description != desired.Description:
			if err := tx.Model(&existing).Updates(map[string]interface{}{"api_group": desired.ApiGroup, "description": desired.Description}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertIntegrationMenus(tx *gorm.DB, authorityID uint, desiredMenus []system.SysBaseMenu) error {
	var authority system.SysAuthority
	if err := tx.Where("authority_id = ?", authorityID).First(&authority).Error; err != nil {
		return err
	}
	menus := make([]system.SysBaseMenu, len(desiredMenus))
	var parentID uint
	for index, desired := range desiredMenus {
		menu, err := upsertIntegrationMenu(tx, desired, parentID)
		if err != nil {
			return err
		}
		if index == 0 {
			parentID = menu.ID
		}
		menus[index] = menu
	}
	for _, menu := range menus {
		var count int64
		if err := tx.Table("sys_authority_menus").Where("sys_authority_authority_id = ? AND sys_base_menu_id = ?", authority.AuthorityId, menu.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := tx.Model(&authority).Association("SysBaseMenus").Append(&menu); err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertIntegrationMenu(tx *gorm.DB, desired system.SysBaseMenu, parentID uint) (system.SysBaseMenu, error) {
	desired.ParentId = parentID
	var existing system.SysBaseMenu
	err := tx.Where("name = ?", desired.Name).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return desired, tx.Create(&desired).Error
	}
	if err != nil {
		return system.SysBaseMenu{}, err
	}
	err = tx.Model(&existing).Updates(map[string]interface{}{
		"menu_level": desired.MenuLevel, "parent_id": parentID, "path": desired.Path,
		"component": desired.Component, "sort": desired.Sort, "title": desired.Meta.Title, "icon": desired.Meta.Icon,
	}).Error
	return existing, err
}

func appendIntegrationPolicies(tx *gorm.DB, policies []gormadapter.CasbinRule) (bool, error) {
	changed := false
	for _, desired := range policies {
		var count int64
		if err := tx.Model(&gormadapter.CasbinRule{}).Where("ptype = ? AND v0 = ? AND v1 = ? AND v2 = ?", desired.Ptype, desired.V0, desired.V1, desired.V2).Count(&count).Error; err != nil {
			return false, err
		}
		if count == 0 {
			if err := tx.Create(&desired).Error; err != nil {
				return false, err
			}
			changed = true
		}
	}
	return changed, nil
}
