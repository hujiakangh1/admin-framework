package blog

import (
	"encoding/xml"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// pageShellPath is the built page of the same release. The service runs in
// <release>/server, next to <release>/web.
const pageShellPath = "../web/index.html"

var siteHostPattern = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

type PageApi struct{}

func (a *PageApi) service() *blogService.PageService {
	return blogService.NewPageService(global.GVA_DB)
}

// Article
// @Summary 获取文章网页（页面头部含本篇标题、描述和分享图片）
// @Tags PublicBlog
// @Produce html
// @Param slug path string true "文章标识"
// @Success 200 {string} string "HTML"
// @Router /public/pages/articles/{slug} [get]
func (a *PageApi) Article(c *gin.Context) { servePage(c, a.service().ArticleMeta) }

// Case
// @Summary 获取案例网页（页面头部含本篇标题、描述和分享图片）
// @Tags PublicBlog
// @Produce html
// @Param slug path string true "案例标识"
// @Success 200 {string} string "HTML"
// @Router /public/pages/cases/{slug} [get]
func (a *PageApi) Case(c *gin.Context) { servePage(c, a.service().CaseMeta) }

func servePage(c *gin.Context, find func(siteURL, slug string) (blogService.PageMeta, error)) {
	shell, err := os.ReadFile(pageShellPath)
	if err != nil {
		global.GVA_LOG.Error("读取博客页面文件失败", zap.Error(err))
		c.String(http.StatusServiceUnavailable, "页面暂不可用")
		return
	}
	page := string(shell)
	if meta, err := find(siteURL(c), c.Param("slug")); err != nil {
		// The page itself still works, and offers to retry.
		global.GVA_LOG.Error("读取博客页面信息失败", zap.Error(err))
	} else {
		page = blogService.RenderPage(page, meta)
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(page))
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapDocument struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

// Sitemap
// @Summary 获取站点地图
// @Tags PublicBlog
// @Produce xml
// @Success 200 {string} string "XML"
// @Router /public/sitemap.xml [get]
func (a *PageApi) Sitemap(c *gin.Context) {
	entries, err := a.service().Sitemap()
	if err != nil {
		global.GVA_LOG.Error("生成站点地图失败", zap.Error(err))
		c.String(http.StatusServiceUnavailable, "站点地图暂不可用")
		return
	}
	site := siteURL(c)
	document := sitemapDocument{URLs: make([]sitemapURL, 0, len(entries))}
	for _, entry := range entries {
		item := sitemapURL{Loc: site + entry.Path}
		if !entry.UpdatedAt.IsZero() {
			item.LastMod = entry.UpdatedAt.UTC().Format(time.RFC3339)
		}
		document.URLs = append(document.URLs, item)
	}
	body, err := xml.Marshal(document)
	if err != nil {
		global.GVA_LOG.Error("生成站点地图失败", zap.Error(err))
		c.String(http.StatusServiceUnavailable, "站点地图暂不可用")
		return
	}
	c.Data(http.StatusOK, "application/xml; charset=utf-8", append([]byte(xml.Header), body...))
}

// siteURL is the address visitors use. IIS passes it on in X-Forwarded-*.
func siteURL(c *gin.Context) string {
	host, scheme := c.GetHeader("X-Forwarded-Host"), "http"
	if !siteHostPattern.MatchString(host) {
		host = c.Request.Host
	}
	if c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + host
}
