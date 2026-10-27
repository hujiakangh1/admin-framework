package blog

import (
	"errors"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type ArticleService struct{ db *gorm.DB }

func NewArticleService(db *gorm.DB) *ArticleService { return &ArticleService{db: db} }
func articleDetail(a model.Article) res.PublicArticleDetail {
	seo := a.SEODescription
	if seo == "" {
		seo = a.Summary
	}
	return res.PublicArticleDetail{PublicArticleSummary: res.PublicArticleSummary{Title: a.Title, Slug: a.Slug, Summary: a.Summary, CoverImageURL: a.CoverImageURL, PublishedAt: a.PublishedAt, Featured: a.Featured}, ContentMarkdown: string(a.ContentMarkdown), SEODescription: seo}
}
func articleAdmin(a model.Article) res.AdminArticle {
	return res.AdminArticle{PublicArticleDetail: articleDetail(a), ID: a.ID, Status: a.Status, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
}
func validateArticle(a model.Article) error {
	return required("发布文章缺少：", "标题", a.Title, "Slug", a.Slug, "摘要", a.Summary, "正文", string(a.ContentMarkdown))
}
func (s *ArticleService) Save(input req.SaveArticleReq) (res.AdminArticle, error) {
	var entity model.Article
	slug, err := ValidateSlug(input.Slug)
	if err != nil {
		return res.AdminArticle{}, err
	}
	for _, field := range []struct {
		value string
		max   int
		label string
	}{{input.Title, 200, "标题"}, {input.Summary, 1000, "摘要"}, {input.SEODescription, 300, "SEO 描述"}, {input.ContentMarkdown, 500000, "正文"}} {
		if err = bounded(field.value, field.max, field.label); err != nil {
			return res.AdminArticle{}, err
		}
	}
	if err = validateMedia(s.db, input.CoverImageURL); err != nil {
		return res.AdminArticle{}, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if input.ID != 0 {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&entity, input.ID).Error; err != nil {
				return err
			}
			if entity.PublishedAt != nil && entity.Slug != slug {
				return invalid("已发布内容不能修改 slug")
			}
			if err := ReplaceReservation(tx, entity.Slug, slug, "article", entity.ID); err != nil {
				return err
			}
		}
		entity.Title = strings.TrimSpace(input.Title)
		entity.Slug = slug
		entity.Summary = strings.TrimSpace(input.Summary)
		entity.ContentMarkdown = model.LongText(input.ContentMarkdown)
		entity.CoverImageURL = input.CoverImageURL
		entity.SEODescription = strings.TrimSpace(input.SEODescription)
		entity.Featured = input.Featured
		if input.ID == 0 {
			entity.Status = model.PublicationStatusDraft
			if err := ReserveSlug(tx, slug, "article", 0); err != nil {
				return err
			}
			if err := tx.Create(&entity).Error; err != nil {
				return err
			}
			return tx.Model(&model.SlugReservation{}).Where("slug = ? AND resource_type = ? AND resource_id = ?", slug, "article", 0).Update("resource_id", entity.ID).Error
		}
		if entity.Status == model.PublicationStatusPublished {
			if err := validateArticle(entity); err != nil {
				return err
			}
		}
		return tx.Save(&entity).Error
	})
	return articleAdmin(entity), err
}
func (s *ArticleService) FindAdminByID(id uint) (res.AdminArticle, error) {
	var a model.Article
	err := s.db.First(&a, id).Error
	return articleAdmin(a), err
}
func (s *ArticleService) Delete(id uint) error {
	result := s.db.Delete(&model.Article{}, id)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}
func (s *ArticleService) Publish(id uint, at *time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var a model.Article
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&a, id).Error; err != nil {
			return err
		}
		if err := validateArticle(a); err != nil {
			return err
		}
		return tx.Model(&a).Updates(map[string]interface{}{"status": model.PublicationStatusPublished, "published_at": publicationTime(at)}).Error
	})
}
func (s *ArticleService) Offline(id uint) error {
	result := s.db.Model(&model.Article{}).Where("id = ?", id).Update("status", model.PublicationStatusDraft)
	if result.Error == nil && result.RowsAffected == 0 {
		var a model.Article
		return s.db.First(&a, id).Error
	}
	return result.Error
}
func (s *ArticleService) FindPublicBySlug(slug string) (res.PublicArticleDetail, error) {
	var a model.Article
	err := s.db.Where("slug = ? AND status = ?", slug, model.PublicationStatusPublished).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrPublicContentNotFound
	}
	return articleDetail(a), err
}
func (s *ArticleService) ListPublic(input req.PublicListReq) (common.PageResult, error) {
	page, size := pagination(input.Page, input.PageSize)
	db := s.db.Model(&model.Article{}).Where("status = ?", model.PublicationStatusPublished)
	if input.Featured != nil && *input.Featured {
		db = db.Where("featured = ?", true)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return common.PageResult{}, err
	}
	rows := []model.Article{}
	err := db.Select("id", "title", "slug", "summary", "cover_image_url", "published_at", "featured").Order("published_at DESC").Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	result := []res.PublicArticleSummary{}
	for _, row := range rows {
		result = append(result, articleDetail(row).PublicArticleSummary)
	}
	return common.PageResult{List: result, Total: total, Page: page, PageSize: size}, err
}
func (s *ArticleService) ListAdmin(input req.AdminListReq) (common.PageResult, error) {
	page, size := pagination(input.Page, input.PageSize)
	db := s.db.Model(&model.Article{})
	if input.Status != "" {
		if input.Status != "draft" && input.Status != "published" {
			return common.PageResult{}, invalid("内容状态无效")
		}
		db = db.Where("status = ?", input.Status)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return common.PageResult{}, err
	}
	rows := []model.Article{}
	err := db.Order("updated_at DESC").Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	result := []res.AdminArticle{}
	for _, row := range rows {
		result = append(result, articleAdmin(row))
	}
	return common.PageResult{List: result, Total: total, Page: page, PageSize: size}, err
}
