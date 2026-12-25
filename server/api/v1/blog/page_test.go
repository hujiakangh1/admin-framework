package blog_test

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const pageShell = `<!doctype html>
<html><head>
<meta property="og:site_name" content="ERP工程手记" />
<!-- page-meta:start -->
<title>ERP工程手记</title>
<meta name="description" content="全站描述" />
<meta property="og:type" content="website" />
<!-- page-meta:end -->
</head><body><div id="app"></div><script src="/assets/a.js"></script></body></html>
`

// usePageShell runs the test from <release>/server, next to <release>/web.
func usePageShell(t *testing.T, html string) {
	t.Helper()
	release := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(release, "server"), 0o700))
	if html != "" {
		require.NoError(t, os.MkdirAll(filepath.Join(release, "web"), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(release, "web", "index.html"), []byte(html), 0o600))
	}
	t.Chdir(filepath.Join(release, "server"))
}

func requestPage(engine *gin.Engine, path string, header map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Host = "127.0.0.1:8888"
	request.Header.Set("X-Forwarded-Host", "blog.example.com")
	request.Header.Set("X-Forwarded-Proto", "https")
	for name, value := range header {
		request.Header.Set(name, value)
	}
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	return writer
}

func publishArticle(t *testing.T, db *gorm.DB, article blogModel.Article) {
	t.Helper()
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	article.Status, article.PublishedAt = blogModel.PublicationStatusPublished, &at
	require.NoError(t, db.Create(&article).Error)
}

func TestArticlePageCarriesItsOwnShareInfo(t *testing.T) {
	engine, db := publicBlogRouter(t)
	usePageShell(t, pageShell)
	publishArticle(t, db, blogModel.Article{
		Title: `BOS "插件" <实践>`, Slug: "bos-plugin", Summary: "摘要", SEODescription: "第一行\n第二行 & 更多",
		ContentMarkdown: "# 正文", CoverImageURL: "uploads/file/cover 1.png",
	})

	response := requestPage(engine, "/public/pages/articles/bos-plugin", nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "text/html; charset=utf-8", response.Header().Get("Content-Type"))
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	body := response.Body.String()
	for _, want := range []string{
		`<title>BOS &#34;插件&#34; &lt;实践&gt; · 技术文章</title>`,
		`<meta name="description" content="第一行 第二行 &amp; 更多" />`,
		`<meta property="og:type" content="article" />`,
		`<meta property="og:title" content="BOS &#34;插件&#34; &lt;实践&gt;" />`,
		`<meta property="og:description" content="第一行 第二行 &amp; 更多" />`,
		`<meta property="og:url" content="https://blog.example.com/articles/bos-plugin" />`,
		`<meta property="og:image" content="https://blog.example.com/api/uploads/file/cover%201.png" />`,
		`<meta property="article:published_time" content="2026-12-01T08:00:00Z" />`,
		// The rest of the page is untouched, so the app still starts.
		`<meta property="og:site_name" content="ERP工程手记" />`,
		`<div id="app"></div><script src="/assets/a.js"></script>`,
	} {
		require.Contains(t, body, want)
	}
	require.Equal(t, 1, strings.Count(body, "<title>"))
	require.Equal(t, 1, strings.Count(body, `property="og:type"`))
	require.NotContains(t, body, "全站描述")
	require.NotContains(t, body, "noindex")
}

func TestCasePageCarriesItsOwnShareInfo(t *testing.T) {
	engine, db := publicBlogRouter(t)
	usePageShell(t, pageShell)
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for _, item := range []blogModel.CaseStudy{
		{Title: "集成案例", Slug: "with-result", Scenario: "制造业", ResultSummary: "减少重复录入", CoverImageURL: "https://cdn.example.com/a.png", Status: blogModel.PublicationStatusPublished, PublishedAt: &at},
		{Title: "无成果", Slug: "no-result", Scenario: "零售业", Status: blogModel.PublicationStatusPublished, PublishedAt: &at},
	} {
		require.NoError(t, db.Create(&item).Error)
	}

	body := requestPage(engine, "/public/pages/cases/with-result", nil).Body.String()
	require.Contains(t, body, `<title>集成案例 · 项目案例</title>`)
	require.Contains(t, body, `<meta property="og:description" content="减少重复录入" />`)
	require.Contains(t, body, `<meta property="og:url" content="https://blog.example.com/cases/with-result" />`)
	require.Contains(t, body, `<meta property="og:image" content="https://cdn.example.com/a.png" />`)

	body = requestPage(engine, "/public/pages/cases/no-result", nil).Body.String()
	require.Contains(t, body, `<meta name="description" content="零售业" />`)
	require.Contains(t, body, `<meta property="og:image" content="https://blog.example.com/share-cover.png" />`)
}

func TestHiddenContentPagesLookLikeMissingOnes(t *testing.T) {
	engine, db := publicBlogRouter(t)
	usePageShell(t, pageShell)
	require.NoError(t, db.Create(&blogModel.Article{Title: "机密草稿", Slug: "draft-one", Summary: "机密摘要", ContentMarkdown: "x", Status: blogModel.PublicationStatusDraft}).Error)
	removed := blogModel.CaseStudy{Title: "机密案例", Slug: "removed-one", Scenario: "机密场景", Status: blogModel.PublicationStatusPublished}
	require.NoError(t, db.Create(&removed).Error)
	require.NoError(t, db.Delete(&removed).Error)

	missing := requestPage(engine, "/public/pages/articles/never-existed", nil)
	require.Equal(t, http.StatusOK, missing.Code)
	require.Contains(t, missing.Body.String(), `<title>页面不存在 - ERP工程手记</title>`)
	require.Contains(t, missing.Body.String(), `<meta name="robots" content="noindex" />`)
	require.Contains(t, missing.Body.String(), `<div id="app"></div>`)
	require.NotContains(t, missing.Body.String(), "never-existed")
	for _, path := range []string{"articles/draft-one", "cases/removed-one", "articles/removed-one"} {
		require.Equal(t, missing.Body.String(), requestPage(engine, "/public/pages/"+path, nil).Body.String(), path)
	}
}

func TestPageStaysUsableWhenContentCannotBeRead(t *testing.T) {
	engine, db := publicBlogRouter(t)
	usePageShell(t, pageShell)
	require.NoError(t, db.Migrator().DropTable(&blogModel.Article{}))
	response := requestPage(engine, "/public/pages/articles/any-article", nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, pageShell, response.Body.String())
}

func TestPageWithoutMarkersOrShell(t *testing.T) {
	engine, db := publicBlogRouter(t)
	publishArticle(t, db, blogModel.Article{Title: "文章", Slug: "some-article", Summary: "摘要", ContentMarkdown: "x"})
	plain := `<html><head><title>旧页面</title></head><body></body></html>`
	usePageShell(t, plain)
	require.Equal(t, plain, requestPage(engine, "/public/pages/articles/some-article", nil).Body.String())

	usePageShell(t, "")
	response := requestPage(engine, "/public/pages/articles/some-article", nil)
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.NotContains(t, response.Body.String(), "index.html")
}

func TestPageIgnoresMalformedForwardedHost(t *testing.T) {
	engine, db := publicBlogRouter(t)
	usePageShell(t, pageShell)
	publishArticle(t, db, blogModel.Article{Title: "文章", Slug: "some-article", Summary: "摘要", ContentMarkdown: "x"})
	for _, host := range []string{`evil.example/"><script>`, "a.example, b.example", "user@evil.example", ""} {
		body := requestPage(engine, "/public/pages/articles/some-article", map[string]string{"X-Forwarded-Host": host, "X-Forwarded-Proto": "javascript"}).Body.String()
		require.Contains(t, body, `<meta property="og:url" content="http://127.0.0.1:8888/articles/some-article" />`, host)
		require.NotContains(t, body, "evil")
	}
}

func TestSitemapListsOnlyPublishedContent(t *testing.T) {
	engine, db := publicBlogRouter(t)
	publishArticle(t, db, blogModel.Article{Title: "文章", Slug: "live-article", Summary: "摘要", ContentMarkdown: "x"})
	require.NoError(t, db.Create(&blogModel.Article{Title: "草稿", Slug: "draft-article", Summary: "摘要", ContentMarkdown: "x", Status: blogModel.PublicationStatusDraft}).Error)
	require.NoError(t, db.Create(&blogModel.CaseStudy{Title: "案例", Slug: "live-case", Scenario: "制造", Status: blogModel.PublicationStatusPublished}).Error)
	updated := time.Date(2026, 12, 2, 9, 30, 0, 0, time.FixedZone("CST", 8*3600))
	require.NoError(t, db.Model(&blogModel.Article{}).Where("slug = ?", "live-article").UpdateColumn("updated_at", updated).Error)

	response := requestPage(engine, "/public/sitemap.xml", nil)
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/xml; charset=utf-8", response.Header().Get("Content-Type"))
	var sitemap struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}
	require.NoError(t, xml.Unmarshal(response.Body.Bytes(), &sitemap))
	require.True(t, strings.HasPrefix(response.Body.String(), `<?xml version="1.0" encoding="UTF-8"?>`))
	dates := map[string]string{}
	for _, entry := range sitemap.URLs {
		dates[strings.TrimPrefix(entry.Loc, "https://blog.example.com")] = entry.LastMod
	}
	require.Len(t, dates, 8)
	for _, path := range []string{"/", "/articles", "/cases", "/certifications", "/projects", "/about"} {
		require.Contains(t, dates, path)
	}
	require.Equal(t, "2026-12-02T01:30:00Z", dates["/articles/live-article"])
	require.NotEmpty(t, dates["/cases/live-case"])
}

func TestSitemapFailureIsNotAnEmptySitemap(t *testing.T) {
	engine, db := publicBlogRouter(t)
	require.NoError(t, db.Migrator().DropTable(&blogModel.CaseStudy{}))
	response := requestPage(engine, "/public/sitemap.xml", nil)
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.NotContains(t, response.Body.String(), "urlset")
}
