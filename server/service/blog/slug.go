package blog

import (
	"errors"
	"regexp"
	"strings"

	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"gorm.io/gorm"
)

var (
	errSlugAlreadyReserved = errors.New("slug 已被文章或案例使用")
	errInvalidSlug         = errors.New("slug 必须为 2-120 位小写 kebab-case")
	kebabCaseSlugPattern   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

func ValidateSlug(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	if len(slug) < 2 || len(slug) > 120 || !kebabCaseSlugPattern.MatchString(slug) {
		return "", errInvalidSlug
	}

	return slug, nil
}

func ReserveSlug(tx *gorm.DB, slug, resourceType string, resourceID uint) error {
	var reservation blogModel.SlugReservation
	err := tx.Where("slug = ?", slug).First(&reservation).Error
	switch {
	case err == nil:
		if reservation.ResourceType == resourceType && reservation.ResourceID == resourceID {
			return nil
		}
		return errSlugAlreadyReserved
	case errors.Is(err, gorm.ErrRecordNotFound):
		if err := tx.Create(&blogModel.SlugReservation{
			Slug:         slug,
			ResourceType: resourceType,
			ResourceID:   resourceID,
		}).Error; err != nil {
			var existing blogModel.SlugReservation
			if lookupErr := tx.Where("slug = ?", slug).First(&existing).Error; lookupErr == nil {
				if existing.ResourceType == resourceType && existing.ResourceID == resourceID {
					return nil
				}
				return errSlugAlreadyReserved
			}
			return err
		}
		return nil
	default:
		return err
	}
}

func ReplaceReservation(tx *gorm.DB, oldSlug, newSlug, resourceType string, resourceID uint) error {
	normalizedSlug, err := ValidateSlug(newSlug)
	if err != nil {
		return err
	}
	if oldSlug == normalizedSlug {
		return ReserveSlug(tx, normalizedSlug, resourceType, resourceID)
	}
	if err := ReserveSlug(tx, normalizedSlug, resourceType, resourceID); err != nil {
		return err
	}

	published, err := hasPublishedPublicURL(tx, oldSlug, resourceType, resourceID)
	if err != nil {
		return err
	}
	if published {
		return nil
	}

	return tx.Where("slug = ? AND resource_type = ? AND resource_id = ?", oldSlug, resourceType, resourceID).
		Delete(&blogModel.SlugReservation{}).Error
}

func hasPublishedPublicURL(tx *gorm.DB, slug, resourceType string, resourceID uint) (bool, error) {
	switch resourceType {
	case "article":
		var article blogModel.Article
		err := tx.Select("id").Where("id = ? AND slug = ? AND published_at IS NOT NULL", resourceID, slug).First(&article).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return err == nil, err
	case "case":
		var caseStudy blogModel.CaseStudy
		err := tx.Select("id").Where("id = ? AND slug = ? AND published_at IS NOT NULL", resourceID, slug).First(&caseStudy).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return err == nil, err
	default:
		return false, nil
	}
}
