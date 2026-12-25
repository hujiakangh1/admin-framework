package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	files "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement/model/request"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"gorm.io/gorm"
)

var Info = new(info)

type info struct{}

// CreateInfo 创建公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) CreateInfo(info *model.Info, actors ...uint) error {
	actor := announcementActor(actors)
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		attachments, ids, err := normalizeAttachments(tx, info.Attachments)
		if err != nil {
			return err
		}
		inlineIDs, err := fileService.ManagedFilesInText(tx, info.Content)
		if err != nil {
			return err
		}
		info.Attachments = attachments
		info.GVA_MODEL = global.GVA_MODEL{}
		if actor > 0 {
			userID := int(actor)
			info.UserID = &userID
		}
		if err := tx.Create(info).Error; err != nil {
			return err
		}
		return fileService.ReplaceAttachmentReferences(tx, "announcement", info.ID, append(ids, inlineIDs...), actor)
	})
}

// DeleteInfo 删除公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) DeleteInfo(ID string) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&model.Info{}, "id = ?", ID).Error; err != nil {
			return err
		}
		return tx.Where("business_type = ? AND business_id = ?", "announcement", ID).Delete(&files.ExaAttachmentReference{}).Error
	})
}

// DeleteInfoByIds 批量删除公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) DeleteInfoByIds(IDs []string) (err error) {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&[]model.Info{}, "id in ?", IDs).Error; err != nil {
			return err
		}
		return tx.Where("business_type = ? AND business_id IN ?", "announcement", IDs).Delete(&files.ExaAttachmentReference{}).Error
	})
}

// UpdateInfo 更新公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) UpdateInfo(info model.Info, actors ...uint) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var existing model.Info
		if err := tx.First(&existing, info.ID).Error; err != nil {
			return err
		}
		attachments, ids, err := normalizeAttachments(tx, info.Attachments)
		if err != nil {
			return err
		}
		inlineIDs, err := fileService.ManagedFilesInText(tx, info.Content)
		if err != nil {
			return err
		}
		if err := tx.Model(&existing).Updates(map[string]any{"title": info.Title, "content": info.Content, "attachments": attachments}).Error; err != nil {
			return err
		}
		return fileService.ReplaceAttachmentReferences(tx, "announcement", info.ID, append(ids, inlineIDs...), announcementActor(actors))
	})
}

// GetInfo 根据ID获取公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) GetInfo(ID string) (info model.Info, err error) {
	err = global.GVA_DB.Where("id = ?", ID).First(&info).Error
	return
}

// GetInfoInfoList 分页获取公告记录
// Author [piexlmax](https://github.com/piexlmax)
func (s *info) GetInfoInfoList(info request.InfoSearch) (list []model.Info, total int64, err error) {
	limit := info.PageSize
	offset := info.PageSize * (info.Page - 1)
	// 创建db
	db := global.GVA_DB.Model(&model.Info{})
	var infos []model.Info
	// 如果有条件搜索 下方会自动创建搜索语句
	if info.StartCreatedAt != nil && info.EndCreatedAt != nil {
		db = db.Where("created_at BETWEEN ? AND ?", info.StartCreatedAt, info.EndCreatedAt)
	}
	err = db.Count(&total).Error
	if err != nil {
		return
	}

	if limit != 0 {
		db = db.Limit(limit).Offset(offset)
	}
	err = db.Order("created_at desc, id desc").Find(&infos).Error
	return infos, total, err
}
func (s *info) GetInfoDataSource() (res map[string][]map[string]any, err error) {
	res = make(map[string][]map[string]any)

	userID := make([]map[string]any, 0)
	global.GVA_DB.Table("sys_users").Select("nick_name as label,id as value").Scan(&userID)
	res["userID"] = userID
	return
}
