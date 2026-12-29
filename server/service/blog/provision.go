package blog

import (
	"context"
	"errors"
	"strconv"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemService "github.com/flipped-aurora/gin-vue-admin/server/service/system"
	"gorm.io/gorm"
)

const (
	httpMethodGET  = "GET"
	httpMethodPOST = "POST"
	blogAPIGroups  = "个人品牌站"
)

var blogPublicGETPaths = []string{
	"/public/articles",
	"/public/articles/:slug",
	"/public/cases",
	"/public/cases/:slug",
	"/public/site-profile",
	"/public/projects",
	"/public/pages/articles/:slug",
	"/public/pages/cases/:slug",
	"/public/sitemap.xml",
}

// PublicGETPaths returns the Blog public GET paths without exposing their backing storage.
func PublicGETPaths() []string {
	return append([]string(nil), blogPublicGETPaths...)
}

// PublicPOSTPaths returns the only paths anonymous visitors may write to.
func PublicPOSTPaths() []string { return []string{"/public/visits"} }

// BlogAPIs is the sole manifest for Blog private API metadata.
var BlogAPIs = []system.SysApi{
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/articles", Description: "获取文章管理列表"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/articles", Description: "创建文章草稿"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/articles/:id", Description: "获取文章管理详情"},
	{ApiGroup: blogAPIGroups, Method: "PUT", Path: "/blog/articles/:id", Description: "更新文章草稿"},
	{ApiGroup: blogAPIGroups, Method: "DELETE", Path: "/blog/articles/:id", Description: "删除文章"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/articles/:id/publish", Description: "发布文章"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/articles/:id/offline", Description: "下线文章"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/cases", Description: "获取案例管理列表"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/cases", Description: "创建案例草稿"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/cases/:id", Description: "获取案例管理详情"},
	{ApiGroup: blogAPIGroups, Method: "PUT", Path: "/blog/cases/:id", Description: "更新案例草稿"},
	{ApiGroup: blogAPIGroups, Method: "DELETE", Path: "/blog/cases/:id", Description: "删除案例"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/cases/:id/publish", Description: "发布案例"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/cases/:id/offline", Description: "下线案例"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/site-profile", Description: "获取站点资料"},
	{ApiGroup: blogAPIGroups, Method: "PUT", Path: "/blog/site-profile", Description: "更新站点资料"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/projects", Description: "获取开源项目列表"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/projects", Description: "新增开源项目"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/projects/:id", Description: "获取开源项目详情"},
	{ApiGroup: blogAPIGroups, Method: "PUT", Path: "/blog/projects/:id", Description: "更新开源项目"},
	{ApiGroup: blogAPIGroups, Method: "DELETE", Path: "/blog/projects/:id", Description: "删除开源项目"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/projects/:id/sync", Description: "同步开源项目"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/projects/sync", Description: "同步全部开源项目"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/visits", Description: "获取访客记录"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/visits/summary", Description: "获取访客汇总"},
	{ApiGroup: blogAPIGroups, Method: "GET", Path: "/blog/visitor-links", Description: "获取专属链接列表"},
	{ApiGroup: blogAPIGroups, Method: "POST", Path: "/blog/visitor-links", Description: "新建专属链接"},
	{ApiGroup: blogAPIGroups, Method: "PUT", Path: "/blog/visitor-links/:id", Description: "修改专属链接名字"},
	{ApiGroup: blogAPIGroups, Method: "DELETE", Path: "/blog/visitor-links/:id", Description: "删除专属链接"},
}

// BlogMenus is the sole manifest for Blog management navigation.
var BlogMenus = []system.SysBaseMenu{
	{MenuLevel: 0, ParentId: 0, Path: "brand-site", Name: "brandSite", Component: "view/routerHolder.vue", Sort: 10, Meta: system.Meta{Title: "个人品牌站", Icon: "document"}},
	{MenuLevel: 1, Path: "articles", Name: "blogArticle", Component: "view/blog/articles/index.vue", Sort: 1, Meta: system.Meta{Title: "文章管理", Icon: "reading"}},
	{MenuLevel: 1, Path: "cases", Name: "blogCase", Component: "view/blog/cases/index.vue", Sort: 2, Meta: system.Meta{Title: "案例管理", Icon: "briefcase"}},
	{MenuLevel: 1, Path: "profile", Name: "blogProfile", Component: "view/blog/profile/index.vue", Sort: 3, Meta: system.Meta{Title: "站点资料", Icon: "user"}},
	{MenuLevel: 1, Path: "projects", Name: "blogProject", Component: "view/blog/projects/index.vue", Sort: 4, Meta: system.Meta{Title: "开源项目", Icon: "link"}},
	{MenuLevel: 1, Path: "visits", Name: "blogVisit", Component: "view/blog/visits/index.vue", Sort: 5, Meta: system.Meta{Title: "访客记录", Icon: "data-analysis"}},
}

// BlogPolicies returns the exact private access rules for one authority.
func BlogPolicies(authorityID uint) []gormadapter.CasbinRule {
	authority := strconv.Itoa(int(authorityID))
	policies := make([]gormadapter.CasbinRule, 0, len(BlogAPIs))
	for _, api := range BlogAPIs {
		policies = append(policies, gormadapter.CasbinRule{
			Ptype: "p", V0: authority, V1: api.Path, V2: api.Method,
		})
	}
	return policies
}

// Provisioner installs only Blog-owned schema and metadata.
type Provisioner struct {
	db           *gorm.DB
	authorityID  uint
	reloadCasbin func() error
}

func NewProvisioner(db *gorm.DB, authorityID uint) *Provisioner {
	return &Provisioner{
		db:           db,
		authorityID:  authorityID,
		reloadCasbin: systemService.CasbinServiceApp.FreshCasbin,
	}
}

// SetPolicyReloader allows maintenance commands to avoid refreshing a serving
// enforcer in their separate process. The API process reloads on restart.
func (p *Provisioner) SetPolicyReloader(reload func() error) {
	p.reloadCasbin = reload
}

// Migrate creates or updates only Blog-owned tables.
func (p *Provisioner) Migrate(ctx context.Context) error {
	if p.db == nil {
		return errors.New("blog provisioner requires a database")
	}
	return p.db.WithContext(ctx).AutoMigrate(
		&blogModel.Article{}, &blogModel.CaseStudy{},
		&blogModel.SiteProfile{}, &blogModel.SlugReservation{},
		&blogModel.GitHubProject{},
		&blogModel.VisitorLink{}, &blogModel.Visit{}, &blogModel.VisitPage{},
	)
}

// Apply upserts Blog metadata without changing non-Blog access.
func (p *Provisioner) Apply(ctx context.Context) error {
	if p.authorityID == 0 {
		return errors.New("blog provisioner requires a non-zero authority ID")
	}
	if p.db == nil {
		return errors.New("blog provisioner requires a database")
	}

	policyChanged := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := upsertBlogAPIs(tx); err != nil {
			return err
		}
		if err := upsertPublicIgnores(tx); err != nil {
			return err
		}
		if err := upsertBlogMenus(tx, p.authorityID); err != nil {
			return err
		}
		changed, err := upsertBlogPolicies(tx, p.authorityID)
		if err != nil {
			return err
		}
		policyChanged = changed
		_, err = NewSiteProfileService(tx).EnsureSingleton(tx)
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

func upsertBlogAPIs(tx *gorm.DB) error {
	for _, desired := range BlogAPIs {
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
			if err := tx.Model(&existing).Updates(map[string]interface{}{
				"api_group":   desired.ApiGroup,
				"description": desired.Description,
			}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func upsertPublicIgnores(tx *gorm.DB) error {
	for method, paths := range map[string][]string{httpMethodGET: PublicGETPaths(), httpMethodPOST: PublicPOSTPaths()} {
		for _, path := range paths {
			var existing system.SysIgnoreApi
			err := tx.Where("method = ? AND path = ?", method, path).First(&existing).Error
			switch {
			case errors.Is(err, gorm.ErrRecordNotFound):
				if err := tx.Create(&system.SysIgnoreApi{Method: method, Path: path}).Error; err != nil {
					return err
				}
			case err != nil:
				return err
			}
		}
	}
	return nil
}

func upsertBlogMenus(tx *gorm.DB, authorityID uint) error {
	var authority system.SysAuthority
	if err := tx.Where("authority_id = ?", authorityID).First(&authority).Error; err != nil {
		return err
	}

	menus := make([]system.SysBaseMenu, len(BlogMenus))
	parent, err := upsertBlogMenu(tx, BlogMenus[0], 0)
	if err != nil {
		return err
	}
	menus[0] = parent
	for index := 1; index < len(BlogMenus); index++ {
		menu, err := upsertBlogMenu(tx, BlogMenus[index], parent.ID)
		if err != nil {
			return err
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

func upsertBlogMenu(tx *gorm.DB, desired system.SysBaseMenu, parentID uint) (system.SysBaseMenu, error) {
	var existing system.SysBaseMenu
	err := tx.Where("name = ?", desired.Name).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		desired.ParentId = parentID
		if err := tx.Create(&desired).Error; err != nil {
			return system.SysBaseMenu{}, err
		}
		return desired, nil
	}
	if err != nil {
		return system.SysBaseMenu{}, err
	}
	if err := tx.Model(&existing).Updates(map[string]interface{}{
		"menu_level": desired.MenuLevel,
		"parent_id":  parentID,
		"path":       desired.Path,
		"component":  desired.Component,
		"sort":       desired.Sort,
		"title":      desired.Meta.Title,
		"icon":       desired.Meta.Icon,
	}).Error; err != nil {
		return system.SysBaseMenu{}, err
	}
	existing.MenuLevel = desired.MenuLevel
	existing.ParentId = parentID
	existing.Path = desired.Path
	existing.Component = desired.Component
	existing.Sort = desired.Sort
	existing.Meta.Title = desired.Meta.Title
	existing.Meta.Icon = desired.Meta.Icon
	return existing, nil
}

func upsertBlogPolicies(tx *gorm.DB, authorityID uint) (bool, error) {
	changed := false
	for _, desired := range BlogPolicies(authorityID) {
		var existing gormadapter.CasbinRule
		err := tx.Where("ptype = ? AND v0 = ? AND v1 = ? AND v2 = ?", desired.Ptype, desired.V0, desired.V1, desired.V2).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&desired).Error; err != nil {
				return false, err
			}
			changed = true
		case err != nil:
			return false, err
		}
	}
	return changed, nil
}
