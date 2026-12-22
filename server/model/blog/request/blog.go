package request

import (
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
)

type SaveArticleReq struct {
	ID              uint   `json:"id" form:"id" swaggerignore:"true"`
	Title           string `json:"title" form:"title"`
	Slug            string `json:"slug" form:"slug"`
	Summary         string `json:"summary" form:"summary"`
	ContentMarkdown string `json:"contentMarkdown" form:"contentMarkdown"`
	CoverImageURL   string `json:"coverImageUrl" form:"coverImageUrl"`
	SEODescription  string `json:"seoDescription" form:"seoDescription"`
	Featured        bool   `json:"featured" form:"featured"`
}

type SaveCaseStudyReq struct {
	ID                      uint     `json:"id" form:"id" swaggerignore:"true"`
	Title                   string   `json:"title" form:"title"`
	Slug                    string   `json:"slug" form:"slug"`
	Scenario                string   `json:"scenario" form:"scenario"`
	ResultSummary           string   `json:"resultSummary" form:"resultSummary"`
	MyRole                  string   `json:"myRole" form:"myRole"`
	PainPoints              string   `json:"painPoints" form:"painPoints"`
	Solution                string   `json:"solution" form:"solution"`
	TechnicalImplementation string   `json:"technicalImplementation" form:"technicalImplementation"`
	ResultMetrics           string   `json:"resultMetrics" form:"resultMetrics"`
	TechnologyStack         []string `json:"technologyStack" form:"technologyStack"`
	CoverImageURL           string   `json:"coverImageUrl" form:"coverImageUrl"`
	SortOrder               int      `json:"sortOrder" form:"sortOrder"`
	Featured                bool     `json:"featured" form:"featured"`
}

type SaveSiteProfileReq struct {
	BrandName             string                `json:"brandName" form:"brandName"`
	RoleDescription       string                `json:"roleDescription" form:"roleDescription"`
	HeroTitle             string                `json:"heroTitle" form:"heroTitle"`
	HeroSummary           string                `json:"heroSummary" form:"heroSummary"`
	AvatarURL             string                `json:"avatarUrl" form:"avatarUrl"`
	BrandLogoURL          string                `json:"brandLogoUrl" form:"brandLogoUrl"`
	Capabilities          []string              `json:"capabilities" form:"capabilities"`
	Biography             string                `json:"biography" form:"biography"`
	ProfessionalFocus     string                `json:"professionalFocus" form:"professionalFocus"`
	CollaborationApproach string                `json:"collaborationApproach" form:"collaborationApproach"`
	ContactChannels       []blog.ContactChannel `json:"contactChannels" form:"contactChannels"`
	// Omitted or null retains existing certifications; [] explicitly clears them.
	Certifications *[]blog.Certification `json:"certifications" form:"certifications"`
}

type PublishReq struct {
	PublishedAt *time.Time `json:"publishedAt" form:"publishedAt"`
}

type PublicListReq struct {
	Featured *bool `json:"featured" form:"featured"`
	commonReq.PageInfo
}

type AdminListReq struct {
	Status string `json:"status" form:"status"`
	commonReq.PageInfo
}

type SaveGitHubProjectReq struct {
	ID                uint   `json:"id" form:"id" swaggerignore:"true"`
	RepositoryURL     string `json:"repositoryUrl" form:"repositoryUrl"`
	CustomDescription string `json:"customDescription" form:"customDescription"`
	SortOrder         int    `json:"sortOrder" form:"sortOrder"`
	IsPublic          bool   `json:"isPublic" form:"isPublic"`
	Featured          bool   `json:"featured" form:"featured"`
}

type AdminProjectListReq struct {
	commonReq.PageInfo
}
