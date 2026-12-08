package system

import (
	"errors"
	"testing"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/response"
)

// setupAuthorityDB builds the role tree 1 -> 2 -> 3 -> 4 plus a separate root 9.
func setupAuthorityDB(t *testing.T, strict bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&system.SysAuthority{}, &system.SysBaseMenu{}, &gormadapter.CasbinRule{}))

	previousDB, previousLog, previousStrict := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.System.UseStrictAuth
	global.GVA_DB = db
	global.GVA_LOG = zap.NewNop()
	global.GVA_CONFIG.System.UseStrictAuth = strict
	t.Cleanup(func() {
		global.GVA_DB = previousDB
		global.GVA_LOG = previousLog
		global.GVA_CONFIG.System.UseStrictAuth = previousStrict
	})

	parents := map[uint]uint{1: 0, 2: 1, 3: 2, 4: 3, 9: 0}
	for _, id := range []uint{1, 2, 3, 4, 9} {
		parent := parents[id]
		require.NoError(t, db.Create(&system.SysAuthority{
			AuthorityId:   id,
			AuthorityName: "role",
			ParentId:      &parent,
			DefaultRouter: "dashboard",
		}).Error)
	}
	return db
}

func parentOf(t *testing.T, db *gorm.DB, id uint) uint {
	t.Helper()
	var authority system.SysAuthority
	require.NoError(t, db.First(&authority, "authority_id = ?", id).Error)
	return *authority.ParentId
}

func ptr(v uint) *uint { return &v }

func TestUpdateAuthorityRejectsParentCycles(t *testing.T) {
	db := setupAuthorityDB(t, false)
	service := &AuthorityService{}

	_, err := service.UpdateAuthority(1, system.SysAuthority{AuthorityId: 2, AuthorityName: "r", ParentId: ptr(2)})
	require.ErrorIs(t, err, ErrAuthorityCycle)

	_, err = service.UpdateAuthority(1, system.SysAuthority{AuthorityId: 2, AuthorityName: "r", ParentId: ptr(4)})
	require.ErrorIs(t, err, ErrAuthorityCycle)
	require.Equal(t, uint(1), parentOf(t, db, 2))

	_, err = service.UpdateAuthority(1, system.SysAuthority{AuthorityId: 4, AuthorityName: "r", ParentId: ptr(9)})
	require.NoError(t, err)
	require.Equal(t, uint(9), parentOf(t, db, 4))
}

func TestUpdateAuthorityStrictModeLimitsTargetAndParent(t *testing.T) {
	db := setupAuthorityDB(t, true)
	service := &AuthorityService{}
	const admin = 2 // non-top role: may manage 3 and 4 only

	_, err := service.UpdateAuthority(admin, system.SysAuthority{AuthorityId: 1, AuthorityName: "r", ParentId: ptr(0)})
	require.EqualError(t, err, "您提交的角色ID不合法")

	_, err = service.UpdateAuthority(admin, system.SysAuthority{AuthorityId: 3, AuthorityName: "r", ParentId: ptr(9)})
	require.ErrorIs(t, err, ErrInvalidParentAuthID)
	_, err = service.UpdateAuthority(admin, system.SysAuthority{AuthorityId: 3, AuthorityName: "r", ParentId: ptr(0)})
	require.ErrorIs(t, err, ErrInvalidParentAuthID)
	require.Equal(t, uint(2), parentOf(t, db, 3))

	updated, err := service.UpdateAuthority(admin, system.SysAuthority{AuthorityId: 4, AuthorityName: "renamed", ParentId: ptr(admin)})
	require.NoError(t, err)
	require.Equal(t, "renamed", updated.AuthorityName)
	require.Equal(t, uint(admin), parentOf(t, db, 4))
}

func TestUpdateAuthorityIgnoresAssociationsAndKeepsDefaultRouter(t *testing.T) {
	db := setupAuthorityDB(t, false)
	service := &AuthorityService{}
	require.NoError(t, db.Create(&system.SysBaseMenu{Name: "secret", Path: "secret"}).Error)
	var menu system.SysBaseMenu
	require.NoError(t, db.First(&menu, "name = ?", "secret").Error)

	_, err := service.UpdateAuthority(1, system.SysAuthority{
		AuthorityId:     3,
		AuthorityName:   "renamed",
		DataAuthorityId: []*system.SysAuthority{{AuthorityId: 1}},
		SysBaseMenus:    []system.SysBaseMenu{menu},
	})
	require.NoError(t, err)

	var authority system.SysAuthority
	require.NoError(t, db.Preload("DataAuthorityId").Preload("SysBaseMenus").First(&authority, "authority_id = ?", 3).Error)
	require.Equal(t, "renamed", authority.AuthorityName)
	require.Equal(t, "dashboard", authority.DefaultRouter)
	require.Equal(t, uint(2), *authority.ParentId)
	require.Empty(t, authority.DataAuthorityId)
	require.Empty(t, authority.SysBaseMenus)
}

func TestCheckParentAuthorityAuth(t *testing.T) {
	setupAuthorityDB(t, true)
	service := &AuthorityService{}

	require.NoError(t, service.CheckParentAuthorityAuth(2, 2))
	require.NoError(t, service.CheckParentAuthorityAuth(2, 4))
	require.ErrorIs(t, service.CheckParentAuthorityAuth(2, 1), ErrInvalidParentAuthID)
	require.ErrorIs(t, service.CheckParentAuthorityAuth(2, 0), ErrInvalidParentAuthID)
	// A top-level role may also use itself and its whole tree.
	require.NoError(t, service.CheckParentAuthorityAuth(1, 3))
}

func policies(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var rules []gormadapter.CasbinRule
	require.NoError(t, db.Order("v0, v1, v2").Find(&rules).Error)
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		out = append(out, r.V0+" "+r.V1+" "+r.V2)
	}
	return out
}

func TestReplaceAuthorityPoliciesDeduplicatesAndRollsBack(t *testing.T) {
	db := setupAuthorityDB(t, false)
	casbin := &CasbinService{}
	require.NoError(t, casbin.AddPolicies(db, [][]string{{"3", "/old", "GET"}, {"4", "/other", "GET"}}))

	err := db.Transaction(func(tx *gorm.DB) error {
		return casbin.ReplaceAuthorityPolicies(tx, 3, []request.CasbinInfo{
			{Path: "/a", Method: "GET"}, {Path: "/a", Method: "GET"}, {Path: "/b", Method: "POST"},
		})
	})
	require.NoError(t, err)
	require.Equal(t, []string{"3 /a GET", "3 /b POST", "4 /other GET"}, policies(t, db))

	// A failure later in the same transaction must leave the previous policies intact.
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := casbin.ReplaceAuthorityPolicies(tx, 3, nil); err != nil {
			return err
		}
		return errors.New("boom")
	})
	require.EqualError(t, err, "boom")
	require.Equal(t, []string{"3 /a GET", "3 /b POST", "4 /other GET"}, policies(t, db))
}

func TestSetApiAuthoritiesRespectsScope(t *testing.T) {
	db := setupAuthorityDB(t, true)
	casbin := &CasbinService{}
	require.NoError(t, casbin.AddPolicies(db, [][]string{{"3", "/x", "GET"}, {"9", "/x", "GET"}}))

	err := casbin.SetApiAuthorities("/x", "GET", []uint{9}, []uint{3, 4})
	require.EqualError(t, err, "您提交的角色ID不合法")

	require.NoError(t, casbin.SetApiAuthorities("/x", "GET", []uint{4, 4}, []uint{3, 4}))
	require.Equal(t, []string{"4 /x GET", "9 /x GET"}, policies(t, db))

	// Without a scope the API's role list is replaced entirely.
	require.NoError(t, casbin.SetApiAuthorities("/x", "GET", []uint{3}, nil))
	require.Equal(t, []string{"3 /x GET"}, policies(t, db))
}

func TestCopyAuthorityStrictModeRejectsOutOfTreeInputs(t *testing.T) {
	db := setupAuthorityDB(t, true)
	service := &AuthorityService{}
	const admin = 2

	copyOf := func(oldID, parent uint, data ...uint) response.SysAuthorityCopyResponse {
		info := response.SysAuthorityCopyResponse{OldAuthorityId: oldID}
		info.Authority = system.SysAuthority{AuthorityId: 50, AuthorityName: "copy", ParentId: ptr(parent)}
		for _, id := range data {
			info.Authority.DataAuthorityId = append(info.Authority.DataAuthorityId, &system.SysAuthority{AuthorityId: id})
		}
		return info
	}

	_, err := service.CopyAuthority(admin, copyOf(1, admin))
	require.EqualError(t, err, "您提交的角色ID不合法")
	_, err = service.CopyAuthority(admin, copyOf(3, 9))
	require.ErrorIs(t, err, ErrInvalidParentAuthID)
	_, err = service.CopyAuthority(admin, copyOf(3, admin, 9))
	require.EqualError(t, err, "您提交的角色ID不合法")

	var count int64
	require.NoError(t, db.Model(&system.SysAuthority{}).Where("authority_id = ?", 50).Count(&count).Error)
	require.Zero(t, count)
}
