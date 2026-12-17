package blog

import (
	"errors"
	"strings"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrPublicContentNotFound = errors.New("内容不存在")

type ArticleService struct{ db *gorm.DB }

func NewArticleService(db *gorm.DB) *ArticleService {
	return &ArticleService{db: db}
}

func (s *ArticleService) Save(req blogReq.SaveArticleReq) (blogRes.AdminArticle, error) {
	slug, err := ValidateSlug(req.Slug)
	if err != nil {
		return blogRes.AdminArticle{}, err
	}
	if err := validateMedia(s.db, strings.TrimSpace(req.CoverImageURL)); err != nil {
		return blogRes.AdminArticle{}, err
	}
	if err := validateMarkdownImages(s.db, "正文", req.ContentMarkdown); err != nil {
		return blogRes.AdminArticle{}, err
	}

	var article blog.Article
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if req.ID == 0 {
			article = blog.Article{Status: blog.PublicationStatusDraft}
			if err := tx.Create(&article).Error; err != nil {
				return err
			}
			if err := ReserveSlug(tx, slug, "article", article.ID); err != nil {
				return err
			}
		} else {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&article, req.ID).Error; err != nil {
				return err
			}
			if article.PublishedAt != nil && article.Slug != slug {
				return errors.New("已发布内容不能修改 slug")
			}
			if err := ReplaceReservation(tx, article.Slug, slug, "article", article.ID); err != nil {
				return err
			}
		}

		article.Title = strings.TrimSpace(req.Title)
		article.Slug = slug
		article.Summary = strings.TrimSpace(req.Summary)
		article.ContentMarkdown = blog.LongText(req.ContentMarkdown)
		article.CoverImageURL = strings.TrimSpace(req.CoverImageURL)
		article.SEODescription = strings.TrimSpace(req.SEODescription)
		article.Featured = req.Featured
		if article.Status == blog.PublicationStatusPublished {
			if err := required("发布文章缺少：", "标题", article.Title, "Slug", article.Slug, "摘要", article.Summary, "正文", string(article.ContentMarkdown)); err != nil {
				return err
			}
		}
		return tx.Save(&article).Error
	})
	if err != nil {
		return blogRes.AdminArticle{}, err
	}
	return toAdminArticle(article), nil
}

func (s *ArticleService) Delete(id uint) error {
	return s.db.Delete(&blog.Article{}, id).Error
}

func (s *ArticleService) FindAdminByID(id uint) (blogRes.AdminArticle, error) {
	var article blog.Article
	if err := s.db.First(&article, id).Error; err != nil {
		return blogRes.AdminArticle{}, err
	}
	return toAdminArticle(article), nil
}

func (s *ArticleService) ListAdmin(req blogReq.AdminListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.Article{})
	if req.Status != "" {
		query = query.Where("status = ?", req.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var articles []blog.Article
	if err := query.Order("id DESC").Scopes(req.Paginate()).Find(&articles).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.AdminArticle, len(articles))
	for i := range articles {
		list[i] = toAdminArticle(articles[i])
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *ArticleService) ListPublic(req blogReq.PublicListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.Article{}).
		Where("status = ?", blog.PublicationStatusPublished)
	if req.Featured != nil {
		query = query.Where("featured = ?", *req.Featured)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var articles []blog.Article
	if err := query.Select("title", "slug", "summary", "cover_image_url", "published_at", "featured").
		Order("published_at DESC").Order("id DESC").Scopes(req.Paginate()).Find(&articles).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.PublicArticleSummary, len(articles))
	for i := range articles {
		list[i] = toPublicArticleSummary(articles[i])
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *ArticleService) FindPublicBySlug(slug string) (blogRes.PublicArticleDetail, error) {
	var article blog.Article
	err := s.db.Select("title", "slug", "summary", "content_markdown", "cover_image_url", "seo_description", "published_at", "featured").
		Where("slug = ? AND status = ?", slug, blog.PublicationStatusPublished).
		First(&article).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return blogRes.PublicArticleDetail{}, ErrPublicContentNotFound
	}
	if err != nil {
		return blogRes.PublicArticleDetail{}, err
	}
	return toPublicArticleDetail(article), nil
}

func (s *ArticleService) Publish(id uint, publishedAt *time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var article blog.Article
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&article, id).Error; err != nil {
			return err
		}
		for _, field := range []struct {
			value string
			label string
		}{
			{article.Title, "标题"},
			{article.Slug, "链接标识"},
			{article.Summary, "摘要"},
			{string(article.ContentMarkdown), "正文"},
		} {
			if strings.TrimSpace(field.value) == "" {
				return errors.New("发布文章缺少：" + field.label)
			}
		}
		at := time.Now().UTC()
		if publishedAt != nil {
			at = publishedAt.UTC()
		}
		return tx.Model(&article).Updates(map[string]interface{}{
			"status":       blog.PublicationStatusPublished,
			"published_at": at,
		}).Error
	})
}

func (s *ArticleService) Offline(id uint) error {
	return s.db.Model(&blog.Article{}).Where("id = ?", id).Update("status", blog.PublicationStatusDraft).Error
}

func toPublicArticleSummary(article blog.Article) blogRes.PublicArticleSummary {
	return blogRes.PublicArticleSummary{
		Title:         article.Title,
		Slug:          article.Slug,
		Summary:       article.Summary,
		CoverImageURL: article.CoverImageURL,
		PublishedAt:   article.PublishedAt,
		Featured:      article.Featured,
	}
}

func toPublicArticleDetail(article blog.Article) blogRes.PublicArticleDetail {
	seoDescription := article.SEODescription
	if seoDescription == "" {
		seoDescription = article.Summary
	}
	return blogRes.PublicArticleDetail{
		PublicArticleSummary: toPublicArticleSummary(article),
		ContentMarkdown:      string(article.ContentMarkdown),
		SEODescription:       seoDescription,
	}
}

func toAdminArticle(article blog.Article) blogRes.AdminArticle {
	return blogRes.AdminArticle{
		PublicArticleDetail: toPublicArticleDetail(article),
		ID:                  article.ID,
		Status:              article.Status,
		CreatedAt:           article.CreatedAt,
		UpdatedAt:           article.UpdatedAt,
	}
}
