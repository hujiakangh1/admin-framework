package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// KingdeeLingxingSchedule is one automatic sync plan edited in the sync center.
type KingdeeLingxingSchedule struct {
	global.GVA_MODEL
	ScheduleType    string     `json:"scheduleType" form:"scheduleType" gorm:"size:64;not null;uniqueIndex;comment:计划类型"`
	Enabled         bool       `json:"enabled" form:"enabled" gorm:"not null;default:false;comment:是否开启"`
	IntervalMinutes int        `json:"intervalMinutes" form:"intervalMinutes" gorm:"not null;comment:频率(分钟)"`
	NextRunAt       *time.Time `json:"nextRunAt" form:"nextRunAt" gorm:"index;comment:下次运行时间"`
	LastRunAt       *time.Time `json:"lastRunAt" form:"lastRunAt" gorm:"comment:上次运行时间"`
	LastStatus      string     `json:"lastStatus" form:"lastStatus" gorm:"size:32;comment:上次运行结果"`
	LastMessage     string     `json:"lastMessage" form:"lastMessage" gorm:"size:255;comment:上次运行说明"`
	LastRunID       string     `json:"lastRunId" form:"lastRunId" gorm:"size:64;comment:上次运行批次ID"`
	UpdatedBy       uint       `json:"updatedBy" form:"updatedBy" gorm:"comment:最后修改人"`
}

func (KingdeeLingxingSchedule) TableName() string {
	return "kdlx_schedules"
}
