package example

import (
	"errors"
	"mime/multipart"
	"net/url"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example/request"
	"gorm.io/gorm"
)

//@author: [piexlmax](https://github.com/piexlmax)
//@function: Upload
//@description: 创建文件上传记录
//@param: file model.ExaFileUploadAndDownload
//@return: error

func (e *FileUploadAndDownloadService) Upload(file example.ExaFileUploadAndDownload) error {
	return global.GVA_DB.Create(&file).Error
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: FindFile
//@description: 查询文件记录
//@param: id uint
//@return: model.ExaFileUploadAndDownload, error

func (e *FileUploadAndDownloadService) FindFile(id uint) (example.ExaFileUploadAndDownload, error) {
	var file example.ExaFileUploadAndDownload
	err := global.GVA_DB.Where("id = ?", id).First(&file).Error
	return file, err
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: DeleteFile
//@description: 删除文件记录
//@param: file model.ExaFileUploadAndDownload
//@return: err error

func (e *FileUploadAndDownloadService) DeleteFile(file example.ExaFileUploadAndDownload) (err error) {
	return e.deleteManagedFile(file.ID, 0, false)
}

// EditFileName 编辑文件名或者备注
func (e *FileUploadAndDownloadService) EditFileName(file example.ExaFileUploadAndDownload) (err error) {
	var fileFromDb example.ExaFileUploadAndDownload
	return global.GVA_DB.Where("id = ?", file.ID).First(&fileFromDb).Update("name", file.Name).Error
}

func (e *FileUploadAndDownloadService) EditFileNameForUser(file example.ExaFileUploadAndDownload, userID uint) error {
	if file.ID == 0 || strings.TrimSpace(file.Name) == "" || len(file.Name) > 255 {
		return errors.New("文件名参数无效")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var stored example.ExaFileUploadAndDownload
		if err := tx.First(&stored, file.ID).Error; err != nil {
			return ErrFileUnavailable
		}
		if !fileCanMutate(stored, userID) {
			return ErrFileAccessDenied
		}
		if stored.Status == "deleting" {
			return ErrFileUnavailable
		}
		return tx.Model(&stored).Update("name", strings.TrimSpace(file.Name)).Error
	})
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: GetFileRecordInfoList
//@description: 分页获取数据
//@param: info request.ExaAttachmentCategorySearch
//@return: list interface{}, total int64, err error

func (e *FileUploadAndDownloadService) GetFileRecordInfoList(info request.ExaAttachmentCategorySearch) (list []example.ExaFileUploadAndDownload, total int64, err error) {
	return e.GetFileRecordInfoListForUser(info, 0)
}

func (e *FileUploadAndDownloadService) GetFileRecordInfoListForUser(info request.ExaAttachmentCategorySearch, userID uint) (list []example.ExaFileUploadAndDownload, total int64, err error) {
	if info.Page < 1 {
		info.Page = 1
	}
	if info.PageSize < 1 {
		info.PageSize = 10
	}
	if info.PageSize > 100 {
		info.PageSize = 100
	}
	limit := info.PageSize
	offset := info.PageSize * (info.Page - 1)
	db := global.GVA_DB.Model(&example.ExaFileUploadAndDownload{})
	db = db.Where("status <> ?", "deleting").Where("visibility <> ? OR owner_id = ?", "private", userID)
	db = db.Where("status <> ? OR owner_id = ?", "temporary", userID)

	if len(info.Keyword) > 0 {
		db = db.Where("name LIKE ?", "%"+info.Keyword+"%")
	}

	if info.ClassId > 0 {
		db = db.Where("class_id = ?", info.ClassId)
	}

	err = db.Count(&total).Error
	if err != nil {
		return
	}
	err = db.Limit(limit).Offset(offset).Order("id desc").Find(&list).Error
	return list, total, err
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: UploadFile
//@description: 根据配置文件判断是文件上传到本地或者七牛云
//@param: header *multipart.FileHeader, noSave string
//@return: file model.ExaFileUploadAndDownload, err error

func (e *FileUploadAndDownloadService) UploadFile(header *multipart.FileHeader, noSave string, classId int) (file example.ExaFileUploadAndDownload, err error) {
	return e.UploadManagedFile(header, UploadOptions{Scene: "image", Visibility: "public", Temporary: noSave != "0", ClassID: classId})
}

//@author: [piexlmax](https://github.com/piexlmax)
//@function: ImportURL
//@description: 导入URL
//@param: file model.ExaFileUploadAndDownload
//@return: error

func (e *FileUploadAndDownloadService) ImportURL(file *[]example.ExaFileUploadAndDownload) error {
	if len(*file) < 1 || len(*file) > 100 {
		return errors.New("每次最多导入100个文件地址")
	}
	for index := range *file {
		// Import grants no ownership over objects and cannot forge lifecycle state.
		imported := (*file)[index]
		parsed, err := url.Parse(imported.Url)
		if err != nil || parsed.User != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.ContainsAny(imported.Url, "\\\r\n") || len(imported.Url) > 2048 {
			return errors.New("请使用有效的 HTTP 或 HTTPS 文件地址")
		}
		(*file)[index] = example.ExaFileUploadAndDownload{Name: imported.Name, Url: imported.Url, Tag: imported.Tag, ClassId: imported.ClassId, Visibility: "public", Status: "active"}
	}
	return global.GVA_DB.Create(file).Error
}

func (e *FileUploadAndDownloadService) persistServerUploadedFile(file example.ExaFileUploadAndDownload) error {
	file.IsServerUploaded = true

	var existing example.ExaFileUploadAndDownload
	err := global.GVA_DB.Where(&example.ExaFileUploadAndDownload{
		Key: file.Key,
		Url: file.Url,
	}).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return e.Upload(file)
	}
	if err != nil {
		return err
	}
	if !existing.IsServerUploaded {
		return global.GVA_DB.Model(&existing).Update("is_server_uploaded", true).Error
	}
	return nil
}
