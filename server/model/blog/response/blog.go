package response

import (
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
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
	MyRole        string `json:"myRole"`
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

type PublicGitHubProject struct {
	Platform    string     `json:"platform"` // github | gitee
	Owner       string     `json:"owner"`
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	Description string     `json:"description"`
	Language    string     `json:"language"`
	Stars       int        `json:"stars"`
	Forks       int        `json:"forks"`
	Topics      []string   `json:"topics"`
	HomepageURL string     `json:"homepageUrl"`
	Archived    bool       `json:"archived"`
	PushedAt    *time.Time `json:"pushedAt"`
	Featured    bool       `json:"featured"`
}

type AdminGitHubProject struct {
	PublicGitHubProject
	ID                uint       `json:"id"`
	RepositoryURL     string     `json:"repositoryUrl"`
	CustomDescription string     `json:"customDescription"`
	GitHubDescription string     `json:"githubDescription"`
	SortOrder         int        `json:"sortOrder"`
	IsPublic          bool       `json:"isPublic"`
	SyncStatus        string     `json:"syncStatus"`
	SyncError         string     `json:"syncError"`
	SyncedAt          *time.Time `json:"syncedAt"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// AdminProjectListResult is the admin project page plus whether a sync-all is
// still running, so the admin page can tell when it has finished.
type AdminProjectListResult struct {
	commonRes.PageResult
	SyncAllRunning bool `json:"syncAllRunning"`
}

type SyncAllResult struct {
	Started bool `json:"started"`
}
