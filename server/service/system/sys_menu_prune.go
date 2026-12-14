package system

import (
	"errors"
	"sort"

	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

// RetiredMenuRoots lists the top-level menus that are no longer shipped:
// 编程辅助、插件系统、示例文件、服务器状态. Their pages and APIs stay in the code base;
// only navigation entries are removed.
var RetiredMenuRoots = []string{"systemTools", "plugin", "example", "state"}

const (
	keptMediaMenuName   = "upload"
	keptMediaMenuParent = "superAdmin"
	keptMediaMenuSort   = 13
	fallbackRouter      = "dashboard"
)

// MenuPrunePlan describes what PruneRetiredMenus changes in an existing database.
type MenuPrunePlan struct {
	Delete           []system.SysBaseMenu // retired roots and all their descendants
	MoveMedia        *system.SysBaseMenu  // media library moved under superAdmin, if applicable
	ResetAuthorities []uint               // roles whose default router points at a deleted menu
}

// PlanRetiredMenuPrune reads the database and reports the changes without writing.
func PlanRetiredMenuPrune(db *gorm.DB) (plan MenuPrunePlan, err error) {
	var menus []system.SysBaseMenu
	if err = db.Find(&menus).Error; err != nil {
		return plan, err
	}
	byID := make(map[uint]system.SysBaseMenu, len(menus))
	children := make(map[uint][]uint)
	var superAdminID uint
	for _, menu := range menus {
		byID[menu.ID] = menu
		children[menu.ParentId] = append(children[menu.ParentId], menu.ID)
		if menu.ParentId == 0 && menu.Name == keptMediaMenuParent {
			superAdminID = menu.ID
		}
	}

	retired := make(map[string]bool, len(RetiredMenuRoots))
	for _, name := range RetiredMenuRoots {
		retired[name] = true
	}
	var queue []uint
	for _, menu := range menus {
		if menu.ParentId == 0 && retired[menu.Name] {
			queue = append(queue, menu.ID)
		}
	}

	deleteIDs := make(map[uint]bool)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		menu := byID[id]
		// Keep the media library (and anything under it) when it can be re-homed.
		if menu.Name == keptMediaMenuName && menu.ParentId != 0 && superAdminID != 0 {
			moved := menu
			plan.MoveMedia = &moved
			continue
		}
		if deleteIDs[id] {
			continue
		}
		deleteIDs[id] = true
		plan.Delete = append(plan.Delete, menu)
		queue = append(queue, children[id]...)
	}
	sort.Slice(plan.Delete, func(i, j int) bool { return plan.Delete[i].ID < plan.Delete[j].ID })

	if len(plan.Delete) > 0 {
		names := make([]string, 0, len(plan.Delete))
		for _, menu := range plan.Delete {
			names = append(names, menu.Name)
		}
		var authorities []system.SysAuthority
		if err = db.Where("default_router IN ?", names).Find(&authorities).Error; err != nil {
			return plan, err
		}
		for _, authority := range authorities {
			plan.ResetAuthorities = append(plan.ResetAuthorities, authority.AuthorityId)
		}
	}
	return plan, nil
}

// PruneRetiredMenus removes the retired menus in one transaction. It is idempotent.
func PruneRetiredMenus(db *gorm.DB) (plan MenuPrunePlan, err error) {
	err = db.Transaction(func(tx *gorm.DB) error {
		plan, err = PlanRetiredMenuPrune(tx)
		if err != nil {
			return err
		}
		if plan.MoveMedia != nil {
			var parent system.SysBaseMenu
			if err := tx.Where("parent_id = ? AND name = ?", 0, keptMediaMenuParent).First(&parent).Error; err != nil {
				return err
			}
			if err := tx.Model(&system.SysBaseMenu{}).Where("id = ?", plan.MoveMedia.ID).
				Updates(map[string]interface{}{"parent_id": parent.ID, "sort": keptMediaMenuSort}).Error; err != nil {
				return err
			}
		}
		if len(plan.ResetAuthorities) > 0 {
			if err := tx.Model(&system.SysAuthority{}).Where("authority_id IN ?", plan.ResetAuthorities).
				Update("default_router", fallbackRouter).Error; err != nil {
				return err
			}
		}
		if len(plan.Delete) == 0 {
			return nil
		}
		ids := make([]uint, 0, len(plan.Delete))
		for _, menu := range plan.Delete {
			ids = append(ids, menu.ID)
		}
		// Same cleanup set as BaseMenuService.DeleteBaseMenu, applied to the whole subtree.
		steps := []struct {
			model interface{}
			query string
		}{
			{&system.SysBaseMenuParameter{}, "sys_base_menu_id IN ?"},
			{&system.SysBaseMenuBtn{}, "sys_base_menu_id IN ?"},
			{&system.SysAuthorityBtn{}, "sys_menu_id IN ?"},
			{&system.SysAuthorityMenu{}, "sys_base_menu_id IN ?"},
			{&system.SysBaseMenu{}, "id IN ?"},
		}
		for _, step := range steps {
			if err := tx.Where(step.query, ids).Delete(step.model).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return MenuPrunePlan{}, errors.Join(errors.New("清理下线菜单失败"), err)
	}
	return plan, nil
}
