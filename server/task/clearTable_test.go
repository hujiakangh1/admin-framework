package task

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestClearTableDropsOldHubLogs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &system.JwtBlacklist{}, &integration.HubTaskLog{}, &integration.HubDocLink{}, &blog.Visit{}, &blog.VisitPage{}))
	day := 24 * time.Hour
	old, recent := time.Now().Add(-181*day), time.Now().Add(-179*day)
	for _, at := range []time.Time{old, recent} {
		log := integration.HubTaskLog{TaskID: 1, Result: integration.HubResultSuccess}
		log.CreatedAt = at
		require.NoError(t, db.Create(&log).Error)
	}
	link := integration.HubDocLink{KeyHash: integration.HubKeyHash("f", "1", "X")}
	link.CreatedAt = old
	require.NoError(t, db.Create(&link).Error)

	require.NoError(t, ClearTable(db))
	var logs []integration.HubTaskLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	require.WithinDuration(t, recent, logs[0].CreatedAt, time.Second)
	var links int64
	require.NoError(t, db.Model(&integration.HubDocLink{}).Count(&links).Error)
	require.EqualValues(t, 1, links)
}

func TestClearTableDropsOldBlogVisits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &system.JwtBlacklist{}, &integration.HubTaskLog{}, &blog.Visit{}, &blog.VisitPage{}, &blog.VisitorLink{}))
	day := 24 * time.Hour
	old, recent := time.Now().UTC().Add(-181*day), time.Now().UTC().Add(-179*day)
	link := blog.VisitorLink{Name: "甲公司-简历", Code: "abcdefgh"}
	link.CreatedAt = old
	require.NoError(t, db.Create(&link).Error)
	for _, at := range []time.Time{old, recent} {
		visit := blog.Visit{VisitorID: "v", StartedAt: at, LastSeenAt: at}
		require.NoError(t, db.Create(&visit).Error)
		require.NoError(t, db.Create(&blog.VisitPage{VisitID: visit.ID, Path: "/", ViewedAt: at}).Error)
	}

	require.NoError(t, ClearTable(db))
	var visits []blog.Visit
	require.NoError(t, db.Find(&visits).Error)
	require.Len(t, visits, 1)
	require.WithinDuration(t, recent, visits[0].StartedAt, time.Second)
	var pages []blog.VisitPage
	require.NoError(t, db.Find(&pages).Error)
	require.Len(t, pages, 1)
	require.Equal(t, visits[0].ID, pages[0].VisitID)
	var links int64
	require.NoError(t, db.Model(&blog.VisitorLink{}).Count(&links).Error)
	require.EqualValues(t, 1, links)
}
