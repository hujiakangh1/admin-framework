package task

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestClearTableDropsOldHubLogs(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &system.JwtBlacklist{}, &integration.HubTaskLog{}, &integration.HubDocLink{}))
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
