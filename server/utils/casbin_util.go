package utils

import (
	"sync"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const casbinModelText = `
		[request_definition]
		r = sub, obj, act
		
		[policy_definition]
		p = sub, obj, act
		
		[role_definition]
		g = _, _
		
		[policy_effect]
		e = some(where (p.eft == allow))
		
		[matchers]
		m = r.sub == p.sub && keyMatch2(r.obj,p.obj) && r.act == p.act
		`

var (
	casbinMu       sync.RWMutex
	casbinEnforcer *casbin.SyncedCachedEnforcer
	// casbinDB is the connection casbinEnforcer was built for (or last tried).
	casbinDB *gorm.DB
)

// GetCasbin 获取casbin实例
//
// The enforcer is bound to the connection in global.GVA_DB. When that
// connection is replaced (system reload, web initialization) the enforcer is
// rebuilt on the new one, so policy reads and writes never use a closed
// connection. Building is attempted once per connection.
func GetCasbin() *casbin.SyncedCachedEnforcer {
	db := global.GVA_DB
	casbinMu.RLock()
	enforcer, bound := casbinEnforcer, casbinDB
	casbinMu.RUnlock()
	if db == nil || db == bound {
		return enforcer
	}

	casbinMu.Lock()
	defer casbinMu.Unlock()
	if casbinDB == db {
		return casbinEnforcer
	}
	casbinDB = db
	if built := newCasbinEnforcer(db); built != nil {
		casbinEnforcer = built
	}
	return casbinEnforcer
}

func newCasbinEnforcer(db *gorm.DB) *casbin.SyncedCachedEnforcer {
	a, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		zap.L().Error("适配数据库失败请检查casbin表是否为InnoDB引擎!", zap.Error(err))
		return nil
	}
	m, err := model.NewModelFromString(casbinModelText)
	if err != nil {
		zap.L().Error("字符串加载模型失败!", zap.Error(err))
		return nil
	}
	e, err := casbin.NewSyncedCachedEnforcer(m, a)
	if err != nil {
		zap.L().Error("创建casbin实例失败!", zap.Error(err))
		return nil
	}
	e.SetExpireTime(60 * 60)
	if err := e.LoadPolicy(); err != nil {
		zap.L().Error("加载casbin策略失败!", zap.Error(err))
	}
	return e
}
