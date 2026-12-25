package blog

import (
	"errors"
	"html"
	"net/url"
	"strings"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"gorm.io/gorm"
)

const (
	// The part of web/index.html that differs from page to page.
	pageMetaStart = "<!-- page-meta:start -->"
	pageMetaEnd   = "<!-- page-meta:end -->"

	// Served from web/public, for content without a cover.
	defaultShareImage = "/share-cover.png"
	// Where the site exposes this API, and with it the uploaded images.
	publicAPIPrefix = "/api"
)

// PageMeta is what search engines and chat tools read about one public page.
type PageMeta struct {
	PageTitle   string // browser tab
	Title       string // share card
	Description string
	URL         string
	ImageURL    string
	PublishedAt *time.Time
	NoIndex     bool
}

// SitemapEntry is one public address. UpdatedAt is zero for list pages.
type SitemapEntry struct {
	Path      string
	UpdatedAt time.Time
}

type PageService struct{ db *gorm.DB }

func NewPageService(db *gorm.DB) *PageService { return &PageService{db: db} }

// ArticleMeta describes a published article. Drafts, removed and unknown
// articles all give the same answer.
func (s *PageService) ArticleMeta(siteURL, slug string) (PageMeta, error) {
	article, err := NewArticleService(s.db).FindPublicBySlug(slug)
	if errors.Is(err, ErrPublicContentNotFound) {
		return missingPage(), nil
	}
	if err != nil {
		return PageMeta{}, err
	}
	return PageMeta{
		PageTitle:   article.Title + " · 技术文章",
		Title:       article.Title,
		Description: article.SEODescription,
		URL:         siteURL + "/articles/" + article.Slug,
		ImageURL:    shareImageURL(siteURL, article.CoverImageURL),
		PublishedAt: article.PublishedAt,
	}, nil
}

// CaseMeta is ArticleMeta for a case study.
func (s *PageService) CaseMeta(siteURL, slug string) (PageMeta, error) {
	item, err := NewCaseStudyService(s.db).FindPublicBySlug(slug)
	if errors.Is(err, ErrPublicContentNotFound) {
		return missingPage(), nil
	}
	if err != nil {
		return PageMeta{}, err
	}
	description := item.ResultSummary
	if description == "" {
		description = item.Scenario
	}
	return PageMeta{
		PageTitle:   item.Title + " · 项目案例",
		Title:       item.Title,
		Description: description,
		URL:         siteURL + "/cases/" + item.Slug,
		ImageURL:    shareImageURL(siteURL, item.CoverImageURL),
		PublishedAt: item.PublishedAt,
	}, nil
}

// Sitemap lists the public pages and all published content.
func (s *PageService) Sitemap() ([]SitemapEntry, error) {
	entries := []SitemapEntry{
		{Path: "/"}, {Path: "/articles"}, {Path: "/cases"},
		{Path: "/certifications"}, {Path: "/projects"}, {Path: "/about"},
	}
	for _, content := range []struct {
		model  interface{}
		prefix string
	}{{&blog.Article{}, "/articles/"}, {&blog.CaseStudy{}, "/cases/"}} {
		var rows []struct {
			Slug      string
			UpdatedAt time.Time
		}
		if err := s.db.Model(content.model).Select("slug", "updated_at").
			Where("status = ?", blog.PublicationStatusPublished).
			Order("published_at DESC").Order("id DESC").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			entries = append(entries, SitemapEntry{Path: content.prefix + row.Slug, UpdatedAt: row.UpdatedAt})
		}
	}
	return entries, nil
}

// RenderPage puts meta into the marked part of web/index.html. A page without
// the markers is returned as it is.
func RenderPage(shell string, meta PageMeta) string {
	before, rest, ok := strings.Cut(shell, pageMetaStart)
	if !ok {
		return shell
	}
	_, after, ok := strings.Cut(rest, pageMetaEnd)
	if !ok {
		return shell
	}

	var head strings.Builder
	tag := func(kind, name, value string) {
		if value = singleLine(value); value != "" {
			head.WriteString("\n    <meta " + kind + `="` + name + `" content="` + html.EscapeString(value) + `" />`)
		}
	}
	head.WriteString("\n    <title>" + html.EscapeString(singleLine(meta.PageTitle)) + "</title>")
	// No canonical link: in-app navigation keeps this head, and phones would
	// then share the address of the page that was opened first.
	if meta.NoIndex {
		tag("name", "robots", "noindex")
	} else {
		tag("name", "description", meta.Description)
		tag("property", "og:type", "article")
		tag("property", "og:title", meta.Title)
		tag("property", "og:description", meta.Description)
		tag("property", "og:url", meta.URL)
		tag("property", "og:image", meta.ImageURL)
		if meta.PublishedAt != nil {
			tag("property", "article:published_time", meta.PublishedAt.UTC().Format(time.RFC3339))
		}
	}
	return before + pageMetaStart + head.String() + "\n    " + pageMetaEnd + after
}

func missingPage() PageMeta {
	return PageMeta{PageTitle: "页面不存在 - ERP工程手记", NoIndex: true}
}

func singleLine(value string) string { return strings.Join(strings.Fields(value), " ") }

// shareImageURL turns a stored cover into a full address, with the same rules as
// getUrl in web/src/utils/image.ts.
func shareImageURL(siteURL, cover string) string {
	fallback := siteURL + defaultShareImage
	if cover == "" {
		return fallback
	}
	parsed, err := url.Parse(cover)
	if err != nil {
		return fallback
	}
	if parsed.Scheme == "https" || parsed.Scheme == "http" {
		return parsed.String()
	}
	if parsed.Scheme != "" || parsed.Host != "" {
		return fallback
	}
	return siteURL + publicAPIPrefix + "/" + strings.TrimPrefix(parsed.String(), "/")
}
