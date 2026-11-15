package service

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	files "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func TestAnnouncementBindsAttachmentsTransactionally(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "announcement.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Info{}, &files.ExaFileUploadAndDownload{}, &files.ExaAttachmentReference{}))
	previous := global.GVA_DB
	global.GVA_DB = db
	t.Cleanup(func() { global.GVA_DB = previous; raw, _ := db.DB(); raw.Close() })
	expires := time.Now().Add(time.Hour)
	file := files.ExaFileUploadAndDownload{Name: "private.pdf", OwnerID: 7, Visibility: "private", Status: "temporary", ExpiresAt: &expires}
	require.NoError(t, db.Create(&file).Error)
	info := model.Info{Title: "测试公告", Attachments: datatypes.JSON([]byte(`[{"fileId":1,"name":"private.pdf","url":"/fileUploadAndDownload/download/1"}]`))}
	require.Error(t, Info.CreateInfo(&info, 8))
	var count int64
	require.NoError(t, db.Model(&model.Info{}).Count(&count).Error)
	require.Zero(t, count)
	info.ID = 0
	require.NoError(t, Info.CreateInfo(&info, 7))
	fileID := file.ID
	file = files.ExaFileUploadAndDownload{}
	require.NoError(t, db.First(&file, fileID).Error)
	require.Equal(t, "active", file.Status)
	require.Nil(t, file.ExpiresAt)
	require.NoError(t, db.Model(&files.ExaAttachmentReference{}).Where("file_id = ?", file.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
	info.Attachments = datatypes.JSON([]byte(`[]`))
	require.NoError(t, Info.UpdateInfo(info, 7))
	require.NoError(t, db.Model(&files.ExaAttachmentReference{}).Where("file_id = ?", file.ID).Count(&count).Error)
	require.Zero(t, count)
}
