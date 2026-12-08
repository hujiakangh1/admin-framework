package response

import (
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
)

type PublicArticleSummary struct {
	Title         string     `json:"title"`
	Slug          string     `json:"slug"`
	Summary       string     `json:"summary"`
	CoverImageURL string     `json:"coverImageUrl"`
	PublishedAt   *time.Time `json:"publishedAt"`
	Featured      bool       `json:"featured"`
}

type PublicArticleDetail struct {
	PublicArticleSummary
	ContentMarkdown string `json:"contentMarkdown"`
	SEODescription  string `json:"seoDescription"`
}

type PublicCaseSummary struct {
	Title         string `json:"title"`
	Slug          string `json:"slug"`
	Scenario      string `json:"scenario"`
	ResultSummary string `json:"resultSummary"`
	CoverImageURL string `json:"coverImageUrl"`
	Featured      bool   `json:"featured"`
}

type PublicCaseDetail struct {
	PublicCaseSummary
	PainPoints              string     `json:"painPoints"`
	Solution                string     `json:"solution"`
	TechnicalImplementation string     `json:"technicalImplementation"`
	ResultMetrics           string     `json:"resultMetrics"`
	TechnologyStack         []string   `json:"technologyStack"`
	PublishedAt             *time.Time `json:"publishedAt"`
}

type PublicSiteProfile struct {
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
	Certifications        []PublicCertification `json:"certifications"`
}

type PublicCertification struct {
	Name              string `json:"name"`
	Issuer            string `json:"issuer"`
	CertificateNumber string `json:"certificateNumber"`
	IssuedOn          string `json:"issuedOn"`
	ExpiresOn         string `json:"expiresOn"`
	ImageURL          string `json:"imageUrl"`
	VerificationURL   string `json:"verificationUrl"`
	SortOrder         int    `json:"sortOrder"`
	Featured          bool   `json:"featured"`
}

type AdminArticle struct {
	PublicArticleDetail
	ID        uint      `json:"id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type AdminCaseStudy struct {
	PublicCaseDetail
	ID        uint      `json:"id"`
	Status    string    `json:"status"`
	SortOrder int       `json:"sortOrder"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type AdminSiteProfile struct {
	PublicSiteProfile
	Certifications []blog.Certification `json:"certifications"`
	ID             uint                 `json:"id"`
	CreatedAt      time.Time            `json:"createdAt"`
	UpdatedAt      time.Time            `json:"updatedAt"`
}
