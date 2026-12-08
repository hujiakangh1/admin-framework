package system

import (
	"errors"
	"strconv"

	"gorm.io/gorm"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	_ "github.com/go-sql-driver/mysql"
)

//@author: [piexlmax](https://github.com/piexlmax)
//@function: UpdateCasbin
//@description: 更新casbin权限
//@param: authorityId string, casbinInfos []request.CasbinInfo
//@return: error

type CasbinService struct{}

var CasbinServiceApp = new(CasbinService)

func (casbinService *CasbinService) UpdateCasbin(adminAuthorityID, AuthorityID uint, casbinInfos []request.CasbinInfo) error {

	err := AuthorityServiceApp.CheckAuthorityIDAuth(adminAuthorityID, AuthorityID)
	if err != nil {
		return err
	}
	if err = casbinService.CheckApisWithinAdmin(adminAuthorityID, casbinInfos); err != nil {
		return err
	}

	// 先删后增放在同一事务里：写入失败时回滚，角色不会丢掉原有的 API 权限
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		return casbinService.ReplaceAuthorityPolicies(tx, AuthorityID, casbinInfos)
	})
	if err != nil {
		return err
	}
	return casbinService.FreshCasbin()
}

// CheckApisWithinAdmin 严格模式下，只能分配当前角色自己可见的 API
func (casbinService *CasbinService) CheckApisWithinAdmin(adminAuthorityID uint, casbinInfos []request.CasbinInfo) error {
	if !global.GVA_CONFIG.System.UseStrictAuth || len(casbinInfos) == 0 {
		return nil
	}
	apis, err := ApiServiceApp.GetAllApis(adminAuthorityID)
	if err != nil {
		return err
	}
	allowed := make(map[string]struct{}, len(apis))
	for i := range apis {
		allowed[apis[i].Path+" "+apis[i].Method] = struct{}{}
	}
	for i := range casbinInfos {
		if _, ok := allowed[casbinInfos[i].Path+" "+casbinInfos[i].Method]; !ok {
			return errors.New("存在api不在权限列表中")
		}
	}
	return nil
}

// ReplaceAuthorityPolicies 在给定事务内用 casbinInfos 全量替换角色的 API 策略（自动去重）
// 调用方需在事务提交后调用 FreshCasbin 使策略生效
func (casbinService *CasbinService) ReplaceAuthorityPolicies(tx *gorm.DB, AuthorityID uint, casbinInfos []request.CasbinInfo) error {
	authorityId := strconv.Itoa(int(AuthorityID))
	rules := [][]string{}
	deduplicateMap := make(map[string]bool)
	for _, v := range casbinInfos {
		key := v.Path + " " + v.Method
		if !deduplicateMap[key] {
			deduplicateMap[key] = true
			rules = append(rules, []string{authorityId, v.Path, v.Method})
		}
	}
	if err := casbinService.RemoveFilteredPolicy(tx, authorityId); err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	return casbinService.AddPolicies(tx, rules)
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: UpdateCasbinApi
//@description: API更新随动
//@param: oldPath string, newPath string, oldMethod string, newMethod string
//@return: error

func (casbinService *CasbinService) UpdateCasbinApi(oldPath string, newPath string, oldMethod string, newMethod string) error {
	err := global.GVA_DB.Model(&gormadapter.CasbinRule{}).Where("v1 = ? AND v2 = ?", oldPath, oldMethod).Updates(map[string]interface{}{
		"v1": newPath,
		"v2": newMethod,
	}).Error
	if err != nil {
		return err
	}

	e := utils.GetCasbin()
	return e.LoadPolicy()
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: GetPolicyPathByAuthorityId
//@description: 获取权限列表
//@param: authorityId string
//@return: pathMaps []request.CasbinInfo

func (casbinService *CasbinService) GetPolicyPathByAuthorityId(AuthorityID uint) (pathMaps []request.CasbinInfo) {
	e := utils.GetCasbin()
	authorityId := strconv.Itoa(int(AuthorityID))
	list, _ := e.GetFilteredPolicy(0, authorityId)
	for _, v := range list {
		pathMaps = append(pathMaps, request.CasbinInfo{
			Path:   v[1],
			Method: v[2],
		})
	}
	return pathMaps
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: ClearCasbin
//@description: 清除匹配的权限
//@param: v int, p ...string
//@return: bool

func (casbinService *CasbinService) ClearCasbin(v int, p ...string) bool {
	e := utils.GetCasbin()
	success, _ := e.RemoveFilteredPolicy(v, p...)
	return success
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: RemoveFilteredPolicy
//@description: 使用数据库方法清理筛选的politicy 此方法需要调用FreshCasbin方法才可以在系统中即刻生效
//@param: db *gorm.DB, authorityId string
//@return: error

func (casbinService *CasbinService) RemoveFilteredPolicy(db *gorm.DB, authorityId string) error {
	return db.Delete(&gormadapter.CasbinRule{}, "v0 = ?", authorityId).Error
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: SyncPolicy
//@description: 同步目前数据库的policy 此方法需要调用FreshCasbin方法才可以在系统中即刻生效
//@param: db *gorm.DB, authorityId string, rules [][]string
//@return: error

func (casbinService *CasbinService) SyncPolicy(db *gorm.DB, authorityId string, rules [][]string) error {
	err := casbinService.RemoveFilteredPolicy(db, authorityId)
	if err != nil {
		return err
	}
	return casbinService.AddPolicies(db, rules)
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: AddPolicies
//@description: 添加匹配的权限
//@param: v int, p ...string
//@return: bool

func (casbinService *CasbinService) AddPolicies(db *gorm.DB, rules [][]string) error {
	var casbinRules []gormadapter.CasbinRule
	for i := range rules {
		casbinRules = append(casbinRules, gormadapter.CasbinRule{
			Ptype: "p",
			V0:    rules[i][0],
			V1:    rules[i][1],
			V2:    rules[i][2],
		})
	}
	return db.Create(&casbinRules).Error
}

func (casbinService *CasbinService) FreshCasbin() (err error) {
	e := utils.GetCasbin()
	err = e.LoadPolicy()
	return err
}

// GetAuthoritiesByApi 获取拥有指定API权限的所有角色ID
func (casbinService *CasbinService) GetAuthoritiesByApi(path, method string) (authorityIds []uint, err error) {
	var rules []gormadapter.CasbinRule
	err = global.GVA_DB.Where("ptype = 'p' AND v1 = ? AND v2 = ?", path, method).Find(&rules).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		id, e := strconv.Atoi(r.V0)
		if e == nil {
			authorityIds = append(authorityIds, uint(id))
		}
	}
	return authorityIds, nil
}

// SetApiAuthorities 全量覆盖某API关联的角色列表
// scope 为 nil 时覆盖全部角色；否则只在 scope 内的角色中增删，scope 外角色的该 API 权限保持不变
func (casbinService *CasbinService) SetApiAuthorities(path, method string, authorityIds []uint, scope []uint) error {
	var scopeKeys []string
	if scope != nil {
		inScope := make(map[uint]struct{}, len(scope))
		for _, id := range scope {
			inScope[id] = struct{}{}
			scopeKeys = append(scopeKeys, strconv.Itoa(int(id)))
		}
		for _, id := range authorityIds {
			if _, ok := inScope[id]; !ok {
				return errors.New("您提交的角色ID不合法")
			}
		}
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 1. 删除该API已有的角色关联（限定范围时只删范围内的）
		del := tx.Where("ptype = 'p' AND v1 = ? AND v2 = ?", path, method)
		if scope != nil {
			if len(scopeKeys) == 0 {
				return nil
			}
			del = del.Where("v0 IN ?", scopeKeys)
		}
		if err := del.Delete(&gormadapter.CasbinRule{}).Error; err != nil {
			return err
		}
		// 2. 批量插入新的关联记录（去重）
		seen := make(map[uint]bool, len(authorityIds))
		newRules := make([]gormadapter.CasbinRule, 0, len(authorityIds))
		for _, authorityId := range authorityIds {
			if seen[authorityId] {
				continue
			}
			seen[authorityId] = true
			newRules = append(newRules, gormadapter.CasbinRule{
				Ptype: "p",
				V0:    strconv.Itoa(int(authorityId)),
				V1:    path,
				V2:    method,
			})
		}
		if len(newRules) == 0 {
			return nil
		}
		return tx.Create(&newRules).Error
	})
}
