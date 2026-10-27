package request

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"time"
)

type PublicListReq struct {
	Page     int   `json:"page" form:"page"`
	PageSize int   `json:"pageSize" form:"pageSize"`
	Featured *bool `json:"featured" form:"featured"`
}
type AdminListReq struct {
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"pageSize" form:"pageSize"`
	Status   string `json:"status" form:"status"`
}
type SaveArticleReq struct {
	ID              uint   `json:"-"`
	Title           string `json:"title"`
	Slug            string `json:"slug"`
	Summary         string `json:"summary"`
	ContentMarkdown string `json:"contentMarkdown"`
	CoverImageURL   string `json:"coverImageUrl"`
	SEODescription  string `json:"seoDescription"`
	Featured        bool   `json:"featured"`
}
type SaveCaseStudyReq struct {
	ID                      uint     `json:"-"`
	Title                   string   `json:"title"`
	Slug                    string   `json:"slug"`
	Scenario                string   `json:"scenario"`
	ResultSummary           string   `json:"resultSummary"`
	PainPoints              string   `json:"painPoints"`
	Solution                string   `json:"solution"`
	TechnicalImplementation string   `json:"technicalImplementation"`
	ResultMetrics           string   `json:"resultMetrics"`
	TechnologyStack         []string `json:"technologyStack"`
	CoverImageURL           string   `json:"coverImageUrl"`
	SortOrder               int      `json:"sortOrder"`
	Featured                bool     `json:"featured"`
}
type SaveSiteProfileReq struct {
	BrandName             string                `json:"brandName"`
	RoleDescription       string                `json:"roleDescription"`
	HeroTitle             string                `json:"heroTitle"`
	HeroSummary           string                `json:"heroSummary"`
	AvatarURL             string                `json:"avatarUrl"`
	BrandLogoURL          string                `json:"brandLogoUrl"`
	Capabilities          []string              `json:"capabilities"`
	Biography             string                `json:"biography"`
	ProfessionalFocus     string                `json:"professionalFocus"`
	CollaborationApproach string                `json:"collaborationApproach"`
	ContactChannels       []blog.ContactChannel `json:"contactChannels"`
}
type PublishReq struct {
	PublishedAt *time.Time `json:"publishedAt"`
}
