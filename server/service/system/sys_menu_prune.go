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
	keptMenuParent = "superAdmin"
	fallbackRouter = "dashboard"
)

// keptMenuSorts lists the menus under a retired root that stay available, with the
// sort value they get under superAdmin: 媒体库 and 公告管理.
var keptMenuSorts = map[string]int{"upload": 13, "anInfo": 14}

// MenuPrunePlan describes what PruneRetiredMenus changes in an existing database.
type MenuPrunePlan struct {
	Delete           []system.SysBaseMenu // retired roots and all their descendants
	Move             []system.SysBaseMenu // kept menus moved under superAdmin, if applicable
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
		if menu.ParentId == 0 && menu.Name == keptMenuParent {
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
		// Keep these menus (and anything under them) when they can be re-homed.
		if _, kept := keptMenuSorts[menu.Name]; kept && menu.ParentId != 0 && superAdminID != 0 {
			plan.Move = append(plan.Move, menu)
			continue
		}
		if deleteIDs[id] {
			continue
		}
		deleteIDs[id] = true
		plan.Delete = append(plan.Delete, menu)
		queue = append(queue, children[id]...)
	}
	sort.Slice(plan.Move, func(i, j int) bool { return plan.Move[i].ID < plan.Move[j].ID })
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
		if len(plan.Move) > 0 {
			var parent system.SysBaseMenu
			if err := tx.Where("parent_id = ? AND name = ?", 0, keptMenuParent).First(&parent).Error; err != nil {
				return err
			}
			for _, menu := range plan.Move {
				if err := tx.Model(&system.SysBaseMenu{}).Where("id = ?", menu.ID).
					Updates(map[string]interface{}{"parent_id": parent.ID, "sort": keptMenuSorts[menu.Name]}).Error; err != nil {
					return err
				}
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
