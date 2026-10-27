package blog

import (
	"errors"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var ErrSlugConflict = errors.New("slug 已被文章或案例使用")
var ErrPublicContentNotFound = errors.New("内容不存在")

func ValidateSlug(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	if len(slug) < 2 || len(slug) > 120 || !slugPattern.MatchString(slug) {
		return "", invalid("slug 必须为 2-120 位小写 kebab-case")
	}
	return slug, nil
}
func ReserveSlug(tx *gorm.DB, slug, resourceType string, resourceID uint) error {
	row := model.SlugReservation{Slug: slug, ResourceType: resourceType, ResourceID: resourceID}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return err
	}
	var existing model.SlugReservation
	if err := tx.First(&existing, "slug = ?", slug).Error; err != nil {
		return err
	}
	if existing.ResourceType != resourceType || existing.ResourceID != resourceID {
		return ErrSlugConflict
	}
	return nil
}
func ReplaceReservation(tx *gorm.DB, oldSlug, newSlug, resourceType string, resourceID uint) error {
	normalized, err := ValidateSlug(newSlug)
	if err != nil {
		return err
	}
	if err = ReserveSlug(tx, normalized, resourceType, resourceID); err != nil {
		return err
	}
	if oldSlug != normalized {
		return tx.Where("slug = ? AND resource_type = ? AND resource_id = ?", oldSlug, resourceType, resourceID).Delete(&model.SlugReservation{}).Error
	}
	return nil
}
