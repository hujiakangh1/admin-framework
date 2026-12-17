package system

import (
	"time"
)

// SysUpgradeRecord remembers which version of a startup access manifest has
// already been applied, so a later release only re-applies what changed.
type SysUpgradeRecord struct {
	// No soft delete: a soft-deleted row would hide the key from lookups and
	// the next insert would hit the unique index on every start.
	ID          uint      `json:"id" gorm:"primarykey"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Key         string    `json:"key" gorm:"size:64;uniqueIndex;not null;comment:升级项"`
	Fingerprint string    `json:"fingerprint" gorm:"size:64;not null;comment:清单指纹"`
	AppliedAt   time.Time `json:"appliedAt" gorm:"comment:登记时间"`
}

func (SysUpgradeRecord) TableName() string {
	return "sys_upgrade_records"
}
