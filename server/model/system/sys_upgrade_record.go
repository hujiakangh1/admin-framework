package system

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// SysUpgradeRecord remembers which version of a startup access manifest has
// already been applied, so a later release only re-applies what changed.
type SysUpgradeRecord struct {
	global.GVA_MODEL
	Key         string    `json:"key" gorm:"size:64;uniqueIndex;not null;comment:升级项"`
	Fingerprint string    `json:"fingerprint" gorm:"size:64;not null;comment:清单指纹"`
	AppliedAt   time.Time `json:"appliedAt" gorm:"comment:登记时间"`
}

func (SysUpgradeRecord) TableName() string {
	return "sys_upgrade_records"
}
