package example

import (
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrFileAccessDenied = errors.New("无权访问此附件")
	ErrFileInUse        = errors.New("文件正在被业务记录使用，请先解除关联")
	ErrFileUnavailable  = errors.New("附件不存在或暂不可用")
)

type UploadOptions struct {
	OwnerID    uint
	Scene      string
	Visibility string
	Temporary  bool
	ClassID    int
}

func (e *FileUploadAndDownloadService) UploadManagedFile(header *multipart.FileHeader, options UploadOptions) (file model.ExaFileUploadAndDownload, err error) {
	if options.Scene == "" {
		options.Scene = "image"
	}
	if options.Visibility == "" {
		options.Visibility = "public"
		if options.Scene == "attachment" {
			options.Visibility = "private"
		}
	}
	if options.Visibility != "public" && options.Visibility != "private" {
		return file, errors.New("无效的附件访问类型")
	}
	if options.ClassID < 0 {
		return file, errors.New("无效的附件分类")
	}
	if options.Visibility == "private" && options.OwnerID == 0 {
		return file, ErrFileAccessDenied
	}
	metadata, err := upload.Validate(header, options.Scene)
	if err != nil {
		return file, err
	}
	storage := global.GVA_CONFIG.System.OssType
	if storage == "" {
		storage = "local"
	}
	var backend upload.OSS
	if options.Visibility == "private" {
		if storage != "local" {
			return file, errors.New("当前存储后端尚未支持私有附件，请使用本地存储")
		}
		backend = &upload.Local{Private: true}
	} else {
		backend, err = upload.NewOssWithType(storage)
		if err != nil {
			return file, errors.Join(ErrAttachmentStorage, err)
		}
	}
	url, key, err := backend.UploadFile(header)
	if err != nil {
		return file, errors.Join(ErrAttachmentStorage, err)
	}
	file = model.ExaFileUploadAndDownload{
		Name: filepath.Base(header.Filename), Url: url, Key: key,
		ClassId: options.ClassID, Tag: strings.TrimPrefix(strings.ToLower(filepath.Ext(header.Filename)), "."),
		IsServerUploaded: true, Size: metadata.Size, Mime: metadata.Mime,
		Width: metadata.Width, Height: metadata.Height, OwnerID: options.OwnerID,
		Storage: storage, Scene: options.Scene, Visibility: options.Visibility, Status: "active",
	}
	if storage == "local" && strings.HasPrefix(file.Mime, "image/") {
		file.ThumbnailKey, file.ThumbnailURL, err = upload.GenerateThumbnail(key, options.Visibility == "private")
		if err != nil {
			return model.ExaFileUploadAndDownload{}, errors.Join(ErrAttachmentStorage, err, backend.DeleteFile(key))
		}
	}
	if options.Temporary {
		expiry := time.Now().Add(24 * time.Hour)
		file.Status, file.ExpiresAt = "temporary", &expiry
	}
	if err = global.GVA_DB.Create(&file).Error; err != nil {
		cleanupErr := backend.DeleteFile(key)
		if file.ThumbnailKey != "" {
			cleanupErr = errors.Join(cleanupErr, backend.DeleteFile(file.ThumbnailKey))
		}
		return model.ExaFileUploadAndDownload{}, errors.Join(ErrAttachmentRegistry, err, cleanupErr)
	}
	if file.Visibility == "private" {
		file.Url = fmt.Sprintf("/fileUploadAndDownload/download/%d", file.ID)
		if file.ThumbnailKey != "" {
			file.ThumbnailURL = file.Url + "?thumbnail=1"
		}
		if err = global.GVA_DB.Model(&file).Updates(map[string]any{"url": file.Url, "thumbnail_url": file.ThumbnailURL}).Error; err != nil {
			// The persisted temporary/deleting row makes a failed cleanup retryable.
			global.GVA_DB.Model(&file).Update("status", "deleting")
			cleanupErr := e.removeFileObjects(file)
			if cleanupErr == nil {
				cleanupErr = global.GVA_DB.Unscoped().Delete(&file).Error
			}
			return model.ExaFileUploadAndDownload{}, errors.Join(ErrAttachmentRegistry, err, cleanupErr)
		}
	}
	file.FileID = file.ID
	return file, nil
}

func fileCanMutate(file model.ExaFileUploadAndDownload, userID uint) bool {
	return userID != 0 && (file.OwnerID == userID || (file.OwnerID == 0 && file.Visibility != "private"))
}

func (e *FileUploadAndDownloadService) DownloadFile(id, userID uint, thumbnail bool) (string, model.ExaFileUploadAndDownload, error) {
	file, err := e.FindFile(id)
	if err != nil {
		return "", file, ErrFileUnavailable
	}
	if file.Visibility == "private" && (userID == 0 || file.OwnerID != userID) {
		return "", model.ExaFileUploadAndDownload{}, ErrFileAccessDenied
	}
	if file.Status == "deleting" || (file.Status == "temporary" && file.ExpiresAt != nil && !file.ExpiresAt.After(time.Now())) {
		return "", file, ErrFileUnavailable
	}
	if !file.IsServerUploaded || (file.Storage != "" && file.Storage != "local") {
		return "", file, ErrFileUnavailable
	}
	if file.Storage == "" && global.GVA_CONFIG.System.OssType != "" && global.GVA_CONFIG.System.OssType != "local" {
		return "", file, ErrFileUnavailable
	}
	key := file.Key
	if thumbnail {
		if file.ThumbnailKey == "" {
			return "", file, ErrFileUnavailable
		}
		key = file.ThumbnailKey
	}
	path, err := upload.LocalObjectPath(key, file.Visibility == "private")
	if err != nil {
		return "", file, ErrFileUnavailable
	}
	stat, err := os.Stat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return "", file, ErrFileUnavailable
	}
	return path, file, nil
}

func (e *FileUploadAndDownloadService) CommitFiles(ids []uint, userID uint) error {
	if userID == 0 || len(ids) == 0 || len(ids) > 100 {
		return ErrFileAccessDenied
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			var file model.ExaFileUploadAndDownload
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&file, id).Error; err != nil {
				return ErrFileUnavailable
			}
			if !fileCanMutate(file, userID) {
				return ErrFileAccessDenied
			}
			if file.Status == "deleting" || (file.Status == "temporary" && file.ExpiresAt != nil && !file.ExpiresAt.After(time.Now())) {
				return ErrFileUnavailable
			}
			if err := tx.Model(&file).Updates(map[string]any{"status": "active", "expires_at": nil}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *FileUploadAndDownloadService) ReleaseFiles(ids []uint, userID uint) error {
	if userID == 0 || len(ids) == 0 || len(ids) > 100 {
		return ErrFileAccessDenied
	}
	for _, id := range ids {
		file, err := e.FindFile(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if !fileCanMutate(file, userID) {
			return ErrFileAccessDenied
		}
		if file.Status != "temporary" {
			continue
		}
		if err := e.deleteManagedFileAt(id, userID, true, true, nil); err != nil {
			return err
		}
	}
	return nil
}

func (e *FileUploadAndDownloadService) DeleteFileForUser(id, userID uint) error {
	return e.deleteManagedFile(id, userID, true)
}

func (e *FileUploadAndDownloadService) deleteManagedFile(id, userID uint, enforceOwner bool) error {
	return e.deleteManagedFileAt(id, userID, enforceOwner, false, nil)
}

func (e *FileUploadAndDownloadService) deleteManagedFileAt(id, userID uint, enforceOwner, temporaryOnly bool, expiredAt *time.Time) error {
	if id == 0 {
		return ErrFileUnavailable
	}
	var file model.ExaFileUploadAndDownload
	skip := false
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&file, id).Error; err != nil {
			return err
		}
		if enforceOwner && !fileCanMutate(file, userID) {
			return ErrFileAccessDenied
		}
		if temporaryOnly && file.Status != "temporary" {
			skip = true
			return nil
		}
		if expiredAt != nil && file.Status != "deleting" && (file.Status != "temporary" || file.ExpiresAt == nil || file.ExpiresAt.After(*expiredAt)) {
			skip = true
			return nil
		}
		used, err := AttachmentInUse(tx, file)
		if err != nil {
			return err
		}
		if used {
			if expiredAt != nil && file.Status == "temporary" {
				skip = true
				return tx.Model(&file).Updates(map[string]any{"status": "active", "expires_at": nil}).Error
			}
			return ErrFileInUse
		}
		return tx.Model(&file).Update("status", "deleting").Error
	})
	if err != nil || skip {
		return err
	}
	if err = e.removeFileObjects(file); err != nil {
		return err
	}
	return global.GVA_DB.Unscoped().Delete(&file).Error
}

func (e *FileUploadAndDownloadService) removeFileObjects(file model.ExaFileUploadAndDownload) error {
	if !file.IsServerUploaded {
		return nil
	}
	storage := file.Storage
	if storage == "" {
		storage = global.GVA_CONFIG.System.OssType
		if storage == "" {
			storage = "local"
		}
	}
	var backend upload.OSS
	var err error
	if storage == "local" {
		backend = &upload.Local{Private: file.Visibility == "private"}
	} else {
		backend, err = upload.NewOssWithType(storage)
	}
	if err != nil {
		return err
	}
	if err = backend.DeleteFile(file.Key); err != nil {
		return err
	}
	if file.ThumbnailKey != "" {
		return backend.DeleteFile(file.ThumbnailKey)
	}
	return nil
}

func (e *FileUploadAndDownloadService) CleanupExpiredFiles(now time.Time) error {
	var files []model.ExaFileUploadAndDownload
	if err := global.GVA_DB.Where("status = ? OR (status = ? AND expires_at <= ?)", "deleting", "temporary", now).Limit(200).Order("id").Find(&files).Error; err != nil {
		return err
	}
	var allErr error
	for _, file := range files {
		err := e.deleteManagedFileAt(file.ID, 0, false, false, &now)
		if err != nil && !errors.Is(err, ErrFileInUse) && !errors.Is(err, gorm.ErrRecordNotFound) {
			allErr = errors.Join(allErr, fmt.Errorf("清理附件 %d: %w", file.ID, err))
		}
	}
	return allErr
}
