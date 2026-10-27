package blog

import (
	"encoding/json"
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

type CaseStudyService struct{ db *gorm.DB }

func NewCaseStudyService(db *gorm.DB) *CaseStudyService { return &CaseStudyService{db: db} }
func caseSummary(a model.CaseStudy) res.PublicCaseSummary {
	return res.PublicCaseSummary{Title: a.Title, Slug: a.Slug, Scenario: a.Scenario, ResultSummary: a.ResultSummary, CoverImageURL: a.CoverImageURL, Featured: a.Featured}
}
func caseDetail(a model.CaseStudy) (res.PublicCaseDetail, error) {
	stack, err := decodeStrings(a.TechnologyStackJSON)
	return res.PublicCaseDetail{PublicCaseSummary: caseSummary(a), PainPoints: string(a.PainPoints), Solution: string(a.Solution), TechnicalImplementation: string(a.TechnicalImplementation), ResultMetrics: string(a.ResultMetrics), TechnologyStack: stack, PublishedAt: a.PublishedAt}, err
}
func caseAdmin(a model.CaseStudy) (res.AdminCaseStudy, error) {
	detail, err := caseDetail(a)
	return res.AdminCaseStudy{PublicCaseDetail: detail, ID: a.ID, Status: a.Status, SortOrder: a.SortOrder, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}, err
}
func validateCase(a model.CaseStudy) error {
	return required("发布案例缺少：", "标题", a.Title, "Slug", a.Slug, "行业/场景", a.Scenario, "背景与痛点", string(a.PainPoints), "解决方案", string(a.Solution), "成果指标", string(a.ResultMetrics))
}
func (s *CaseStudyService) Save(input req.SaveCaseStudyReq) (res.AdminCaseStudy, error) {
	var entity model.CaseStudy
	slug, err := ValidateSlug(input.Slug)
	if err != nil {
		return res.AdminCaseStudy{}, err
	}
	stack, err := stringArray(input.TechnologyStack, 20)
	if err != nil {
		return res.AdminCaseStudy{}, invalid("技术栈必须是字符串数组，最多 20 项且不能为空")
	}
	encoded, _ := json.Marshal(stack)
	for _, field := range []struct {
		value string
		max   int
		label string
	}{{input.Title, 200, "标题"}, {input.Scenario, 300, "场景"}, {input.ResultSummary, 1000, "成果摘要"}, {input.PainPoints, 100000, "痛点"}, {input.Solution, 100000, "解决方案"}, {input.TechnicalImplementation, 100000, "技术实现"}, {input.ResultMetrics, 100000, "成果"}} {
		if err = bounded(field.value, field.max, field.label); err != nil {
			return res.AdminCaseStudy{}, err
		}
	}
	if err = validateMedia(s.db, input.CoverImageURL); err != nil {
		return res.AdminCaseStudy{}, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if input.ID != 0 {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&entity, input.ID).Error; err != nil {
				return err
			}
			if entity.PublishedAt != nil && entity.Slug != slug {
				return invalid("已发布内容不能修改 slug")
			}
			if err := ReplaceReservation(tx, entity.Slug, slug, "case", entity.ID); err != nil {
				return err
			}
		}
		entity.Title = strings.TrimSpace(input.Title)
		entity.Slug = slug
		entity.Scenario = strings.TrimSpace(input.Scenario)
		entity.ResultSummary = strings.TrimSpace(input.ResultSummary)
		entity.PainPoints = model.LongText(input.PainPoints)
		entity.Solution = model.LongText(input.Solution)
		entity.TechnicalImplementation = model.LongText(input.TechnicalImplementation)
		entity.ResultMetrics = model.LongText(input.ResultMetrics)
		entity.TechnologyStackJSON = model.LongText(encoded)
		entity.CoverImageURL = input.CoverImageURL
		entity.SortOrder = input.SortOrder
		entity.Featured = input.Featured
		if input.ID == 0 {
			entity.Status = model.PublicationStatusDraft
			if err := ReserveSlug(tx, slug, "case", 0); err != nil {
				return err
			}
			if err := tx.Create(&entity).Error; err != nil {
				return err
			}
			return tx.Model(&model.SlugReservation{}).Where("slug = ? AND resource_type = ? AND resource_id = ?", slug, "case", 0).Update("resource_id", entity.ID).Error
		}
		if entity.Status == model.PublicationStatusPublished {
			if err := validateCase(entity); err != nil {
				return err
			}
		}
		return tx.Save(&entity).Error
	})
	if err != nil {
		return res.AdminCaseStudy{}, err
	}
	return caseAdmin(entity)
}
func (s *CaseStudyService) FindAdminByID(id uint) (res.AdminCaseStudy, error) {
	var a model.CaseStudy
	if err := s.db.First(&a, id).Error; err != nil {
		return res.AdminCaseStudy{}, err
	}
	return caseAdmin(a)
}
func (s *CaseStudyService) Delete(id uint) error {
	result := s.db.Delete(&model.CaseStudy{}, id)
	if result.Error == nil && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}
func (s *CaseStudyService) Publish(id uint, at *time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var a model.CaseStudy
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&a, id).Error; err != nil {
			return err
		}
		if err := validateCase(a); err != nil {
			return err
		}
		if _, err := decodeStrings(a.TechnologyStackJSON); err != nil {
			return err
		}
		return tx.Model(&a).Updates(map[string]interface{}{"status": model.PublicationStatusPublished, "published_at": publicationTime(at)}).Error
	})
}
func (s *CaseStudyService) Offline(id uint) error {
	result := s.db.Model(&model.CaseStudy{}).Where("id = ?", id).Update("status", model.PublicationStatusDraft)
	if result.Error == nil && result.RowsAffected == 0 {
		var a model.CaseStudy
		return s.db.First(&a, id).Error
	}
	return result.Error
}
func (s *CaseStudyService) FindPublicBySlug(slug string) (res.PublicCaseDetail, error) {
	var a model.CaseStudy
	err := s.db.Where("slug = ? AND status = ?", slug, model.PublicationStatusPublished).First(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrPublicContentNotFound
	}
	if err != nil {
		return res.PublicCaseDetail{}, err
	}
	return caseDetail(a)
}
func (s *CaseStudyService) ListPublic(input req.PublicListReq) (common.PageResult, error) {
	page, size := pagination(input.Page, input.PageSize)
	db := s.db.Model(&model.CaseStudy{}).Where("status = ?", model.PublicationStatusPublished)
	if input.Featured != nil && *input.Featured {
		db = db.Where("featured = ?", true)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		return common.PageResult{}, err
	}
	rows := []model.CaseStudy{}
	err := db.Select("id", "title", "slug", "scenario", "result_summary", "cover_image_url", "featured", "sort_order", "published_at").Order("sort_order ASC").Order("published_at DESC").Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	result := []res.PublicCaseSummary{}
	for _, row := range rows {
		result = append(result, caseSummary(row))
	}
	return common.PageResult{List: result, Total: total, Page: page, PageSize: size}, err
}
func (s *CaseStudyService) ListAdmin(input req.AdminListReq) (common.PageResult, error) {
	page, size := pagination(input.Page, input.PageSize)
	db := s.db.Model(&model.CaseStudy{})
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
	rows := []model.CaseStudy{}
	if err := db.Order("sort_order ASC").Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return common.PageResult{}, err
	}
	result := []res.AdminCaseStudy{}
	for _, row := range rows {
		mapped, err := caseAdmin(row)
		if err != nil {
			return common.PageResult{}, err
		}
		result = append(result, mapped)
	}
	return common.PageResult{List: result, Total: total, Page: page, PageSize: size}, nil
}
