package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingCursor struct {
	global.GVA_MODEL
	SyncType      string     `json:"syncType" form:"syncType" gorm:"size:80;not null;uniqueIndex:idx_kdlx_cursor_identity,priority:1;comment:同步类型"`
	ProfileID     string     `json:"profileId" form:"profileId" gorm:"size:64;uniqueIndex:idx_kdlx_cursor_identity,priority:2;comment:配置组合标识"`
	CursorTime    *time.Time `json:"cursorTime" form:"cursorTime" gorm:"comment:时间游标"`
	CursorToken   string     `json:"cursorToken" form:"cursorToken" gorm:"size:255;comment:分页游标"`
	LastSuccessAt *time.Time `json:"lastSuccessAt" form:"lastSuccessAt" gorm:"comment:上次成功时间"`
	LastErrorAt   *time.Time `json:"lastErrorAt" form:"lastErrorAt" gorm:"comment:上次失败时间"`
}

func (KingdeeLingxingCursor) TableName() string {
	return "kdlx_cursors"
}
