package blog

type ServiceGroup struct {
	ArticleService       ArticleService
	CaseStudyService     CaseStudyService
	SiteProfileService   SiteProfileService
	GitHubProjectService GitHubProjectService
}
