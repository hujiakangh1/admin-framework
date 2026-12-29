package blog_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	visitorA  = "3f2b8c1e-5a4d-4e6f-8a7b-9c0d1e2f3a4b"
	visitorB  = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	chromeWin = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Shared, because loading the data file takes a while.
var testRegions = blogService.NewRegionFinder(filepath.Join("..", "..", blogService.RegionDataPath))

type visitFixture struct {
	t     *testing.T
	db    *gorm.DB
	visit *blogService.VisitService
	links *blogService.VisitorLinkService
	now   time.Time
}

func newVisitFixture(t *testing.T) *visitFixture {
	db := newBlogTestDB(t)
	published := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, db.Create(&[]blog.Article{
		{Title: "BOS 插件开发", Slug: "bos-plugin", Status: blog.PublicationStatusPublished, PublishedAt: &published},
		{Title: "未发布", Slug: "draft-article", Status: blog.PublicationStatusDraft},
	}).Error)
	require.NoError(t, db.Create(&blog.CaseStudy{
		Title: "仓库集成", Slug: "warehouse", Status: blog.PublicationStatusPublished, PublishedAt: &published,
	}).Error)
	f := &visitFixture{
		t: t, db: db,
		visit: blogService.NewVisitService(db, testRegions),
		links: blogService.NewVisitorLinkService(db),
		now:   time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC),
	}
	f.visit.Now = func() time.Time { return f.now }
	return f
}

// open records one page view by visitor. Extra values change the input.
func (f *visitFixture) open(visitor, path string, change ...func(*blogService.VisitInput)) {
	f.t.Helper()
	in := blogService.VisitInput{VisitorID: visitor, Path: path, IP: "116.25.146.177", UserAgent: chromeWin}
	for _, apply := range change {
		apply(&in)
	}
	require.NoError(f.t, f.visit.Record(in))
}

func withRef(code string) func(*blogService.VisitInput) {
	return func(in *blogService.VisitInput) { in.Ref = code }
}

func (f *visitFixture) list(linkID uint) []blogRes.Visit {
	f.t.Helper()
	result, err := f.visit.List(blogReq.VisitListReq{LinkID: linkID, PageInfo: commonReq.PageInfo{Page: 1, PageSize: 100}})
	require.NoError(f.t, err)
	list := result.List.([]blogRes.Visit)
	require.EqualValues(f.t, len(list), result.Total)
	return list
}

func (f *visitFixture) newLink(name string) blogRes.VisitorLink {
	f.t.Helper()
	link, err := f.links.Save(blogReq.SaveVisitorLinkReq{Name: name})
	require.NoError(f.t, err)
	return link
}

func pathsOf(visit blogRes.Visit) []string {
	paths := []string{}
	for _, page := range visit.Pages {
		paths = append(paths, page.Path)
	}
	return paths
}

func TestRecordGroupsPagesIntoVisits(t *testing.T) {
	f := newVisitFixture(t)
	f.open(visitorA, "/", func(in *blogService.VisitInput) { in.Referrer = "www.baidu.com" })
	f.now = f.now.Add(time.Minute)
	f.open(visitorA, "/cases/warehouse")
	f.open(visitorB, "/articles")
	f.now = f.now.Add(29 * time.Minute)
	f.open(visitorA, "/about")

	visits := f.list(0)
	require.Len(t, visits, 2)
	require.Equal(t, []string{"/articles"}, pathsOf(visits[0]), "newest visit first")
	first := visits[1]
	require.Equal(t, []string{"/", "/cases/warehouse", "/about"}, pathsOf(first))
	require.Equal(t, []string{"首页", "仓库集成", "关于我"}, []string{first.Pages[0].Title, first.Pages[1].Title, first.Pages[2].Title})
	require.Equal(t, "百度搜索", first.Source)
	require.Equal(t, "广东 深圳", first.Region)
	require.Equal(t, "116.25.146.177", first.IP)
	require.Equal(t, "Windows", first.Device)
	require.Equal(t, "Chrome", first.Browser)
	require.True(t, first.LastSeenAt.Equal(f.now))
	require.True(t, first.StartedAt.Equal(f.now.Add(-30*time.Minute)))

	f.now = f.now.Add(30*time.Minute + time.Second)
	f.open(visitorA, "/about")
	require.Len(t, f.list(0), 3)
}

func TestRecordSkipsRepeatedPage(t *testing.T) {
	f := newVisitFixture(t)
	f.open(visitorA, "/about")
	f.now = f.now.Add(20 * time.Minute)
	f.open(visitorA, "/about/")
	f.now = f.now.Add(20 * time.Minute)
	f.open(visitorA, "/")
	f.open(visitorA, "/about")

	visits := f.list(0)
	require.Len(t, visits, 1, "a reload keeps the visit going")
	require.Equal(t, []string{"/about", "/", "/about"}, pathsOf(visits[0]))
}

func TestRecordAtTheSameMomentIsOneVisit(t *testing.T) {
	f := newVisitFixture(t)
	var group sync.WaitGroup
	for _, path := range []string{"/", "/articles", "/cases", "/certifications", "/projects", "/about"} {
		group.Add(1)
		go func() {
			defer group.Done()
			if err := f.visit.Record(blogService.VisitInput{VisitorID: visitorA, Path: path, UserAgent: chromeWin}); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	visits := f.list(0)
	require.Len(t, visits, 1)
	require.Len(t, visits[0].Pages, 6)
}

func TestRecordOnlyKnownPages(t *testing.T) {
	f := newVisitFixture(t)
	for _, path := range []string{
		"", "about", "/admin", "/login", "/articles/draft-article", "/articles/no-such", "/articles/warehouse",
		"/articles/a/b", "/articles/Bos-Plugin", "/<script>", "/about?x=1",
	} {
		f.open(visitorA, path)
	}
	require.Empty(t, f.list(0))

	for _, path := range []string{"/", "/articles", "/cases", "/certifications", "/projects", "/about", "/articles/bos-plugin/"} {
		f.open(visitorA, path)
	}
	require.Equal(t, []string{"/", "/articles", "/cases", "/certifications", "/projects", "/about", "/articles/bos-plugin"}, pathsOf(f.list(0)[0]))
}

func TestRecordIgnoresBotsAndBadIDs(t *testing.T) {
	f := newVisitFixture(t)
	f.open(visitorA, "/", func(in *blogService.VisitInput) { in.UserAgent = "Mozilla/5.0 (compatible; Baiduspider/2.0)" })
	for _, id := range []string{"", "1", "3F2B8C1E", visitorA + "x", "' OR 1=1 --"} {
		f.open(id, "/")
	}
	require.Empty(t, f.list(0))
}

func TestRecordAttributesPersonalLink(t *testing.T) {
	f := newVisitFixture(t)
	first, second := f.newLink("甲公司-简历"), f.newLink("乙公司-简历")

	f.open(visitorA, "/")
	f.open(visitorA, "/", withRef(first.Code))
	f.open(visitorA, "/about")
	f.open(visitorA, "/about", withRef(first.Code))
	f.now = f.now.Add(24 * time.Hour)
	f.open(visitorA, "/articles")
	f.open(visitorA, "/", withRef(second.Code))
	f.open(visitorB, "/")

	visits := f.list(0)
	require.Len(t, visits, 5)
	names := []string{}
	for _, visit := range visits {
		names = append(names, visit.LinkName)
	}
	require.Equal(t, []string{"", "乙公司-简历", "甲公司-简历", "甲公司-简历", ""}, names)
	require.Equal(t, []string{"/", "/about"}, pathsOf(visits[3]))

	filtered := f.list(first.ID)
	require.Len(t, filtered, 2)
	require.Equal(t, first.ID, filtered[0].LinkID)

	links, err := f.links.List()
	require.NoError(t, err)
	require.Len(t, links, 2)
	require.Equal(t, "乙公司-简历", links[0].Name, "newest link first")
	require.EqualValues(t, 1, links[0].Visits)
	require.EqualValues(t, 2, links[1].Visits)
	require.True(t, links[1].LastVisitAt.Equal(f.now))
}

func TestRecordIgnoresUnknownRef(t *testing.T) {
	f := newVisitFixture(t)
	f.newLink("甲公司-简历")
	for _, ref := range []string{"singlemessage", "abcdefgh", "' OR 1=1 --"} {
		f.open(visitorA, "/", withRef(ref))
	}
	visits := f.list(0)
	require.Len(t, visits, 1, "an unknown code does not split the visit either")
	require.Zero(t, visits[0].LinkID)
	require.Empty(t, visits[0].LinkName)
}

func TestDeletedLinkKeepsHistory(t *testing.T) {
	f := newVisitFixture(t)
	link := f.newLink("甲公司-简历")
	f.open(visitorA, "/", withRef(link.Code))
	require.NoError(t, f.links.Delete(link.ID))

	f.now = f.now.Add(time.Hour)
	f.open(visitorA, "/about")
	f.open(visitorB, "/", withRef(link.Code))

	visits := f.list(0)
	require.Len(t, visits, 3)
	require.Empty(t, visits[0].LinkName)
	require.Empty(t, visits[1].LinkName)
	require.Equal(t, "甲公司-简历", visits[2].LinkName)
	links, err := f.links.List()
	require.NoError(t, err)
	require.Empty(t, links)
}

func TestVisitListShowsCurrentTitles(t *testing.T) {
	f := newVisitFixture(t)
	f.open(visitorA, "/articles/bos-plugin")
	f.open(visitorA, "/cases/warehouse")
	require.NoError(t, f.db.Model(&blog.Article{}).Where("slug = ?", "bos-plugin").
		Updates(map[string]any{"title": "BOS 插件开发（第二版）", "status": blog.PublicationStatusDraft}).Error)
	require.NoError(t, f.db.Where("slug = ?", "warehouse").Delete(&blog.CaseStudy{}).Error)

	pages := f.list(0)[0].Pages
	require.Len(t, pages, 2)
	require.Equal(t, "BOS 插件开发（第二版）", pages[0].Title)
	require.Equal(t, "仓库集成", pages[1].Title)
}

func TestRecordStopsAtPageLimit(t *testing.T) {
	f := newVisitFixture(t)
	for i := range 210 {
		f.open(visitorA, []string{"/", "/about"}[i%2])
	}
	visits := f.list(0)
	require.Len(t, visits, 1)
	require.Len(t, visits[0].Pages, 200)
}

func TestVisitListPages(t *testing.T) {
	f := newVisitFixture(t)
	for i := range 3 {
		f.open(fmt.Sprintf("3f2b8c1e-5a4d-4e6f-8a7b-9c0d1e2f3a4%d", i), "/")
	}
	result, err := f.visit.List(blogReq.VisitListReq{PageInfo: commonReq.PageInfo{Page: 2, PageSize: 2}})
	require.NoError(t, err)
	require.Len(t, result.List, 1)
	require.EqualValues(t, 3, result.Total)
	require.Equal(t, 2, result.Page)

	result, err = f.visit.List(blogReq.VisitListReq{})
	require.NoError(t, err)
	require.Equal(t, 1, result.Page)
	require.Equal(t, 10, result.PageSize)
}

func TestVisitSummaryUsesBeijingDays(t *testing.T) {
	f := newVisitFixture(t)
	beijing := time.FixedZone("", 8*60*60)
	at := func(day, hour, minute int) { f.now = time.Date(2026, 12, day, hour, minute, 0, 0, beijing) }

	at(21, 23, 59) // outside the last 7 days
	f.open(visitorB, "/articles/bos-plugin")
	at(22, 0, 0)
	f.open(visitorA, "/articles/bos-plugin")
	f.open(visitorA, "/about")
	at(27, 23, 59)
	f.open(visitorA, "/cases/warehouse")
	at(28, 0, 20)
	f.open(visitorA, "/articles/bos-plugin")
	at(28, 0, 25)
	f.open(visitorB, "/")
	at(28, 0, 30)

	summary, err := f.visit.Summary()
	require.NoError(t, err)
	require.Equal(t, blogRes.VisitCount{Visitors: 2, Views: 2}, summary.Today)
	require.Equal(t, blogRes.VisitCount{Visitors: 2, Views: 5}, summary.Last7Days)
	require.Equal(t, blogRes.VisitCount{Visitors: 2, Views: 6}, summary.Last30Days)
	require.Equal(t, []blogRes.PopularPage{
		{Path: "/articles/bos-plugin", Title: "BOS 插件开发", Views: 3},
		{Path: "/cases/warehouse", Title: "仓库集成", Views: 1},
	}, summary.Popular)
}

func TestVisitSummaryWithoutVisits(t *testing.T) {
	f := newVisitFixture(t)
	summary, err := f.visit.Summary()
	require.NoError(t, err)
	require.Zero(t, summary.Last30Days)
	require.NotNil(t, summary.Popular)
	require.Empty(t, f.list(0))
}
