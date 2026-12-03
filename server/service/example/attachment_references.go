package example

import (
	"errors"
	"sort"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReplaceAttachmentReferences must run in the business record's SQL transaction.
// Locking the object rows serializes binding with deletion's pending-state update.
func ReplaceAttachmentReferences(tx *gorm.DB, businessType string, businessID uint, ids []uint, userID uint) error {
	if businessType == "" || businessID == 0 || len(ids) > 100 {
		return errors.New("附件关联参数无效")
	}
	unique := make(map[uint]bool, len(ids))
	for _, id := range ids {
		if id == 0 {
			return ErrFileUnavailable
		}
		unique[id] = true
	}
	ordered := make([]uint, 0, len(unique))
	for id := range unique {
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	// Files already bound to this record may be kept by any editor of it;
	// only newly attached private files must belong to the current user.
	var bound []uint
	if err := tx.Model(&model.ExaAttachmentReference{}).Where("business_type = ? AND business_id = ?", businessType, businessID).Pluck("file_id", &bound).Error; err != nil {
		return err
	}
	alreadyBound := make(map[uint]bool, len(bound))
	for _, id := range bound {
		alreadyBound[id] = true
	}
	for _, id := range ordered {
		var file model.ExaFileUploadAndDownload
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&file, id).Error; err != nil {
			return ErrFileUnavailable
		}
		if file.Visibility == "private" && !alreadyBound[id] && (userID == 0 || file.OwnerID != userID) {
			return ErrFileAccessDenied
		}
		if file.Status == "temporary" && (userID == 0 || file.OwnerID != userID) {
			return ErrFileAccessDenied
		}
		if file.Status == "deleting" || (file.ExpiresAt != nil && !file.ExpiresAt.After(time.Now())) {
			return ErrFileUnavailable
		}
		if err := tx.Model(&file).Updates(map[string]any{"status": "active", "expires_at": nil}).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("business_type = ? AND business_id = ?", businessType, businessID).Delete(&model.ExaAttachmentReference{}).Error; err != nil {
		return err
	}
	for _, id := range ordered {
		ref := model.ExaAttachmentReference{FileID: id, BusinessType: businessType, BusinessID: businessID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ref).Error; err != nil {
			return err
		}
	}
	return nil
}

// ManagedFilesInText resolves only trusted managed public images; it does not
// download external URLs or treat a client-supplied key as storage provenance.
func ManagedFilesInText(tx *gorm.DB, text string) ([]uint, error) {
	var files []model.ExaFileUploadAndDownload
	if err := tx.Where("is_server_uploaded = ? AND visibility <> ? AND status <> ?", true, "private", "deleting").Select("id", "url", "thumbnail_url").Find(&files).Error; err != nil {
		return nil, err
	}
	ids := make([]uint, 0)
	for _, file := range files {
		if file.Url != "" && strings.Contains(text, file.Url) || file.ThumbnailURL != "" && strings.Contains(text, file.ThumbnailURL) {
			ids = append(ids, file.ID)
		}
	}
	return ids, nil
}

// AttachmentInUse also checks legacy URL-based business content, which predates
// explicit file IDs. Table and column names below are server-controlled.
func AttachmentInUse(tx *gorm.DB, file model.ExaFileUploadAndDownload) (bool, error) {
	var count int64
	if tx.Migrator().HasTable(&model.ExaAttachmentReference{}) {
		if err := tx.Model(&model.ExaAttachmentReference{}).Where("file_id = ?", file.ID).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	// Private objects were introduced with exact file-ID references. Substring
	// scans of numeric download URLs would confuse e.g. IDs 1 and 10.
	if file.Url == "" || file.Visibility == "private" {
		return false, nil
	}
	urls := []string{file.Url}
	if file.ThumbnailURL != "" {
		urls = append(urls, file.ThumbnailURL)
	}
	for _, entry := range []struct {
		table   string
		columns []string
	}{
		{"blog_articles", []string{"cover_image_url", "content_markdown"}},
		{"blog_case_studies", []string{"cover_image_url", "pain_points", "solution", "technical_implementation", "result_metrics"}},
		{"blog_site_profiles", []string{"avatar_url", "brand_logo_url", "contact_channels_json", "certifications_json", "biography"}},
		{"gva_announcements_info", []string{"attachments", "content"}},
	} {
		if !tx.Migrator().HasTable(entry.table) {
			continue
		}
		query := tx.Table(entry.table).Where("deleted_at IS NULL")
		conditions := make([]string, 0, len(entry.columns))
		args := make([]any, 0, len(entry.columns))
		for _, column := range entry.columns {
			expression := column
			if tx.Dialector.Name() == "postgres" {
				expression = "CAST(" + column + " AS TEXT)"
			}
			for _, url := range urls {
				conditions = append(conditions, expression+" LIKE ?")
				args = append(args, "%"+url+"%")
			}
		}
		if err := query.Where("("+strings.Join(conditions, " OR ")+")", args...).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}
