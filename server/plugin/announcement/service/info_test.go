package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRequest "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement/model/request"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestGetInfoInfoListReturnsNewestFirst(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "announcement.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Info{}))
	previous := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previous; raw, _ := db.DB(); raw.Close() })
	now := time.Now()
	for _, info := range []model.Info{
		{GVA_MODEL: global.GVA_MODEL{CreatedAt: now.Add(-2 * time.Hour)}, Title: "旧"},
		{GVA_MODEL: global.GVA_MODEL{CreatedAt: now}, Title: "最新"},
		{GVA_MODEL: global.GVA_MODEL{CreatedAt: now.Add(-time.Hour)}, Title: "中间"},
	} {
		require.NoError(t, db.Create(&info).Error)
	}

	list, total, err := Info.GetInfoInfoList(request.InfoSearch{PageInfo: commonRequest.PageInfo{Page: 1, PageSize: 2}})

	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, list, 2)
	require.Equal(t, []string{"最新", "中间"}, []string{list[0].Title, list[1].Title})
}
