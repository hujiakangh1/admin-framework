package blog

import (
	"context"
	"errors"
	adapter "github.com/casbin/gorm-adapter/v3"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	sysService "github.com/flipped-aurora/gin-vue-admin/server/service/system"
	"gorm.io/gorm"
	"strconv"
)

var BlogAPIs = []system.SysApi{
	{ApiGroup: "个人品牌站", Method: "GET", Path: "/blog/articles", Description: "文章管理列表"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/articles", Description: "创建文章草稿"},
	{ApiGroup: "个人品牌站", Method: "GET", Path: "/blog/articles/:id", Description: "文章管理详情"},
	{ApiGroup: "个人品牌站", Method: "PUT", Path: "/blog/articles/:id", Description: "更新文章"},
	{ApiGroup: "个人品牌站", Method: "DELETE", Path: "/blog/articles/:id", Description: "删除文章"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/articles/:id/publish", Description: "发布文章"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/articles/:id/offline", Description: "下线文章"},
	{ApiGroup: "个人品牌站", Method: "GET", Path: "/blog/cases", Description: "案例管理列表"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/cases", Description: "创建案例草稿"},
	{ApiGroup: "个人品牌站", Method: "GET", Path: "/blog/cases/:id", Description: "案例管理详情"},
	{ApiGroup: "个人品牌站", Method: "PUT", Path: "/blog/cases/:id", Description: "更新案例"},
	{ApiGroup: "个人品牌站", Method: "DELETE", Path: "/blog/cases/:id", Description: "删除案例"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/cases/:id/publish", Description: "发布案例"},
	{ApiGroup: "个人品牌站", Method: "POST", Path: "/blog/cases/:id/offline", Description: "下线案例"},
	{ApiGroup: "个人品牌站", Method: "GET", Path: "/blog/site-profile", Description: "获取站点资料"},
	{ApiGroup: "个人品牌站", Method: "PUT", Path: "/blog/site-profile", Description: "更新站点资料"},
}
var BlogMenus = []system.SysBaseMenu{
	{Path: "brand-site", Name: "brandSite", Component: "view/routerHolder.vue", Sort: 10, Meta: system.Meta{Title: "个人品牌站", Icon: "document"}},
	{MenuLevel: 1, Path: "articles", Name: "blogArticle", Component: "view/blog/articles/index.vue", Sort: 1, Meta: system.Meta{Title: "文章管理", Icon: "reading"}},
	{MenuLevel: 1, Path: "cases", Name: "blogCase", Component: "view/blog/cases/index.vue", Sort: 2, Meta: system.Meta{Title: "案例管理", Icon: "briefcase"}},
	{MenuLevel: 1, Path: "profile", Name: "blogProfile", Component: "view/blog/profile/index.vue", Sort: 3, Meta: system.Meta{Title: "站点资料", Icon: "user"}},
}

func BlogPolicies(authorityID uint) []adapter.CasbinRule {
	rows := make([]adapter.CasbinRule, 0, len(BlogAPIs))
	for _, api := range BlogAPIs {
		rows = append(rows, adapter.CasbinRule{Ptype: "p", V0: strconv.FormatUint(uint64(authorityID), 10), V1: api.Path, V2: api.Method})
	}
	return rows
}

type Provisioner struct {
	db           *gorm.DB
	authorityID  uint
	ReloadCasbin func() error
}

func NewProvisioner(db *gorm.DB, authorityID uint) *Provisioner {
	return &Provisioner{db: db, authorityID: authorityID, ReloadCasbin: sysService.CasbinServiceApp.FreshCasbin}
}
func (p *Provisioner) Migrate(ctx context.Context) error {
	return p.db.WithContext(ctx).AutoMigrate(&model.Article{}, &model.CaseStudy{}, &model.SiteProfile{}, &model.SlugReservation{})
}
func (p *Provisioner) Apply(ctx context.Context) error {
	if p.authorityID == 0 {
		return errors.New("目标角色不能为空")
	}
	changed := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var authority system.SysAuthority
		if err := tx.First(&authority, "authority_id = ?", p.authorityID).Error; err != nil {
			return err
		}
		for _, definition := range BlogAPIs {
			var existing system.SysApi
			err := tx.Where("path = ? AND method = ?", definition.Path, definition.Method).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err = tx.Create(&definition).Error; err != nil {
					return err
				}
			} else if err != nil {
				return err
			} else {
				if err = tx.Model(&existing).Updates(map[string]interface{}{"api_group": definition.ApiGroup, "description": definition.Description}).Error; err != nil {
					return err
				}
			}
		}
		var parentID uint
		for _, definition := range BlogMenus {
			definition.ParentId = parentID
			var existing system.SysBaseMenu
			err := tx.Where("name = ?", definition.Name).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if err = tx.Create(&definition).Error; err != nil {
					return err
				}
				existing = definition
			} else if err != nil {
				return err
			} else {
				if err = tx.Model(&existing).Updates(map[string]interface{}{"path": definition.Path, "component": definition.Component, "sort": definition.Sort, "title": definition.Title, "icon": definition.Icon, "parent_id": definition.ParentId, "menu_level": definition.MenuLevel}).Error; err != nil {
					return err
				}
			}
			if parentID == 0 {
				parentID = existing.ID
			}
			var count int64
			if err = tx.Table("sys_authority_menus").Where("sys_authority_authority_id = ? AND sys_base_menu_id = ?", p.authorityID, existing.ID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				if err = tx.Model(&authority).Association("SysBaseMenus").Append(&existing); err != nil {
					return err
				}
			}
		}
		for _, definition := range BlogPolicies(p.authorityID) {
			var count int64
			if err := tx.Model(&adapter.CasbinRule{}).Where("ptype = ? AND v0 = ? AND v1 = ? AND v2 = ?", definition.Ptype, definition.V0, definition.V1, definition.V2).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				if err := tx.Create(&definition).Error; err != nil {
					return err
				}
				changed = true
			}
		}
		_, err := NewSiteProfileService(tx).EnsureSingleton(tx)
		return err
	})
	if err != nil {
		return err
	}
	if changed && p.ReloadCasbin != nil {
		return p.ReloadCasbin()
	}
	return nil
}
