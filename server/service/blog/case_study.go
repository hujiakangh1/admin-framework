package blog

import (
	"encoding/json"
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

var errInvalidTechnologyStack = errors.New("技术栈必须是字符串数组")

type CaseStudyService struct{ db *gorm.DB }

func NewCaseStudyService(db *gorm.DB) *CaseStudyService {
	return &CaseStudyService{db: db}
}

func (s *CaseStudyService) Save(req blogReq.SaveCaseStudyReq) (blogRes.AdminCaseStudy, error) {
	slug, err := ValidateSlug(req.Slug)
	if err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	technologyStackJSON, err := marshalTechnologyStack(req.TechnologyStack)
	if err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	myRole := strings.TrimSpace(req.MyRole)
	if err := bounded(myRole, 300, "我的角色"); err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	if err := validateMedia(s.db, strings.TrimSpace(req.CoverImageURL)); err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	for _, section := range []struct{ label, markdown string }{
		{"背景与痛点", req.PainPoints},
		{"解决方案", req.Solution},
		{"技术实现", req.TechnicalImplementation},
		{"成果指标", req.ResultMetrics},
	} {
		if err := validateMarkdownImages(s.db, section.label, section.markdown); err != nil {
			return blogRes.AdminCaseStudy{}, err
		}
	}

	var caseStudy blog.CaseStudy
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if req.ID == 0 {
			caseStudy = blog.CaseStudy{Status: blog.PublicationStatusDraft}
			if err := tx.Create(&caseStudy).Error; err != nil {
				return err
			}
			if err := ReserveSlug(tx, slug, "case", caseStudy.ID); err != nil {
				return err
			}
		} else {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&caseStudy, req.ID).Error; err != nil {
				return err
			}
			if caseStudy.PublishedAt != nil && caseStudy.Slug != slug {
				return errors.New("已发布内容不能修改 slug")
			}
			if err := ReplaceReservation(tx, caseStudy.Slug, slug, "case", caseStudy.ID); err != nil {
				return err
			}
		}

		caseStudy.Title = strings.TrimSpace(req.Title)
		caseStudy.Slug = slug
		caseStudy.Scenario = strings.TrimSpace(req.Scenario)
		caseStudy.ResultSummary = strings.TrimSpace(req.ResultSummary)
		caseStudy.MyRole = myRole
		caseStudy.PainPoints = blog.LongText(req.PainPoints)
		caseStudy.Solution = blog.LongText(req.Solution)
		caseStudy.TechnicalImplementation = blog.LongText(req.TechnicalImplementation)
		caseStudy.ResultMetrics = blog.LongText(req.ResultMetrics)
		caseStudy.TechnologyStackJSON = blog.LongText(technologyStackJSON)
		caseStudy.CoverImageURL = strings.TrimSpace(req.CoverImageURL)
		caseStudy.SortOrder = req.SortOrder
		caseStudy.Featured = req.Featured
		if caseStudy.Status == blog.PublicationStatusPublished {
			if err := required("发布案例缺少：", "标题", caseStudy.Title, "Slug", caseStudy.Slug, "行业/场景", caseStudy.Scenario, "背景与痛点", string(caseStudy.PainPoints), "解决方案", string(caseStudy.Solution), "成果指标", string(caseStudy.ResultMetrics)); err != nil {
				return err
			}
		}
		return tx.Save(&caseStudy).Error
	})
	if err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	return toAdminCaseStudy(caseStudy)
}

func (s *CaseStudyService) Delete(id uint) error {
	return s.db.Delete(&blog.CaseStudy{}, id).Error
}

func (s *CaseStudyService) FindAdminByID(id uint) (blogRes.AdminCaseStudy, error) {
	var caseStudy blog.CaseStudy
	if err := s.db.First(&caseStudy, id).Error; err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	return toAdminCaseStudy(caseStudy)
}

func (s *CaseStudyService) ListAdmin(req blogReq.AdminListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.CaseStudy{})
	if req.Status != "" {
		query = query.Where("status = ?", req.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var caseStudies []blog.CaseStudy
	if err := query.Order("id DESC").Scopes(req.Paginate()).Find(&caseStudies).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.AdminCaseStudy, len(caseStudies))
	for i := range caseStudies {
		mapped, err := toAdminCaseStudy(caseStudies[i])
		if err != nil {
			return commonRes.PageResult{}, err
		}
		list[i] = mapped
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *CaseStudyService) ListPublic(req blogReq.PublicListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.CaseStudy{}).
		Where("status = ?", blog.PublicationStatusPublished).
		Order("sort_order ASC").
		Order("published_at DESC").
		Order("id DESC")
	if req.Featured != nil {
		query = query.Where("featured = ?", *req.Featured)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var caseStudies []blog.CaseStudy
	if err := query.Select("title", "slug", "scenario", "result_summary", "my_role", "cover_image_url", "featured").
		Scopes(req.Paginate()).Find(&caseStudies).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.PublicCaseSummary, len(caseStudies))
	for i := range caseStudies {
		list[i] = toPublicCaseSummary(caseStudies[i])
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *CaseStudyService) FindPublicBySlug(slug string) (blogRes.PublicCaseDetail, error) {
	var caseStudy blog.CaseStudy
	err := s.db.Select(
		"title", "slug", "scenario", "result_summary", "my_role", "pain_points", "solution",
		"technical_implementation", "result_metrics", "technology_stack_json", "cover_image_url",
		"featured", "published_at",
	).Where("slug = ? AND status = ?", slug, blog.PublicationStatusPublished).First(&caseStudy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return blogRes.PublicCaseDetail{}, ErrPublicContentNotFound
	}
	if err != nil {
		return blogRes.PublicCaseDetail{}, err
	}
	return toPublicCaseDetail(caseStudy)
}

func (s *CaseStudyService) Publish(id uint, publishedAt *time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var caseStudy blog.CaseStudy
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&caseStudy, id).Error; err != nil {
			return err
		}
		for _, field := range []struct {
			value string
			label string
		}{
			{caseStudy.Title, "标题"},
			{caseStudy.Slug, "链接标识"},
			{caseStudy.Scenario, "场景"},
			{string(caseStudy.PainPoints), "痛点"},
			{string(caseStudy.Solution), "解决方案"},
			{string(caseStudy.ResultMetrics), "成果指标"},
		} {
			if strings.TrimSpace(field.value) == "" {
				return errors.New("发布案例缺少：" + field.label)
			}
		}
		at := time.Now().UTC()
		if publishedAt != nil {
			at = publishedAt.UTC()
		}
		return tx.Model(&caseStudy).Updates(map[string]interface{}{
			"status":       blog.PublicationStatusPublished,
			"published_at": at,
		}).Error
	})
}

func (s *CaseStudyService) Offline(id uint) error {
	return s.db.Model(&blog.CaseStudy{}).Where("id = ?", id).Update("status", blog.PublicationStatusDraft).Error
}

func marshalTechnologyStack(stack []string) (string, error) {
	normalized, err := normalizeTechnologyStack(stack)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func normalizeTechnologyStack(stack []string) ([]string, error) {
	if len(stack) > 20 {
		return nil, errInvalidTechnologyStack
	}

	normalized := make([]string, 0, len(stack))
	seen := make(map[string]struct{}, len(stack))
	for _, technology := range stack {
		technology = strings.TrimSpace(technology)
		if technology == "" {
			return nil, errInvalidTechnologyStack
		}
		if _, exists := seen[technology]; exists {
			continue
		}
		seen[technology] = struct{}{}
		normalized = append(normalized, technology)
	}
	return normalized, nil
}

func decodeTechnologyStack(encoded string) ([]string, error) {
	var rawStack []json.RawMessage
	if err := json.Unmarshal([]byte(encoded), &rawStack); err != nil || rawStack == nil {
		return nil, errInvalidTechnologyStack
	}

	stack := make([]string, len(rawStack))
	for i, rawTechnology := range rawStack {
		if string(rawTechnology) == "null" || json.Unmarshal(rawTechnology, &stack[i]) != nil {
			return nil, errInvalidTechnologyStack
		}
	}
	normalized, err := normalizeTechnologyStack(stack)
	if err != nil || len(normalized) != len(stack) {
		return nil, errInvalidTechnologyStack
	}
	for i := range stack {
		if normalized[i] != stack[i] {
			return nil, errInvalidTechnologyStack
		}
	}
	return stack, nil
}

func toPublicCaseSummary(caseStudy blog.CaseStudy) blogRes.PublicCaseSummary {
	return blogRes.PublicCaseSummary{
		Title:         caseStudy.Title,
		Slug:          caseStudy.Slug,
		Scenario:      caseStudy.Scenario,
		ResultSummary: caseStudy.ResultSummary,
		MyRole:        caseStudy.MyRole,
		CoverImageURL: caseStudy.CoverImageURL,
		Featured:      caseStudy.Featured,
	}
}

func toPublicCaseDetail(caseStudy blog.CaseStudy) (blogRes.PublicCaseDetail, error) {
	technologyStack, err := decodeTechnologyStack(string(caseStudy.TechnologyStackJSON))
	if err != nil {
		return blogRes.PublicCaseDetail{}, err
	}
	return blogRes.PublicCaseDetail{
		PublicCaseSummary:       toPublicCaseSummary(caseStudy),
		PainPoints:              string(caseStudy.PainPoints),
		Solution:                string(caseStudy.Solution),
		TechnicalImplementation: string(caseStudy.TechnicalImplementation),
		ResultMetrics:           string(caseStudy.ResultMetrics),
		TechnologyStack:         technologyStack,
		PublishedAt:             caseStudy.PublishedAt,
	}, nil
}

func toAdminCaseStudy(caseStudy blog.CaseStudy) (blogRes.AdminCaseStudy, error) {
	public, err := toPublicCaseDetail(caseStudy)
	if err != nil {
		return blogRes.AdminCaseStudy{}, err
	}
	return blogRes.AdminCaseStudy{
		PublicCaseDetail: public,
		ID:               caseStudy.ID,
		Status:           caseStudy.Status,
		SortOrder:        caseStudy.SortOrder,
		CreatedAt:        caseStudy.CreatedAt,
		UpdatedAt:        caseStudy.UpdatedAt,
	}, nil
}
