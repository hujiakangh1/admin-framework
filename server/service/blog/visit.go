package blog

import (
	"regexp"
	"strings"
	"sync"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"gorm.io/gorm"
)

const (
	// A visitor who returns after a longer pause starts a new visit.
	visitGap = 30 * time.Minute
	// Keeps one browser from growing a visit without end.
	maxVisitPages   = 200
	maxPopularPages = 10
)

// Visits are counted by Beijing days. The Windows server has no time zone
// files, so the zone is spelled out.
var beijing = time.FixedZone("Asia/Shanghai", 8*60*60)

var (
	visitorIDPattern   = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	contentPagePattern = regexp.MustCompile(`^/(articles|cases)/([a-z0-9]+(?:-[a-z0-9]+)*)$`)
)

var fixedPageTitles = map[string]string{
	"/":               "首页",
	"/articles":       "文章列表",
	"/cases":          "案例列表",
	"/certifications": "认证资质",
	"/projects":       "开源项目",
	"/about":          "关于我",
}

// visitRecordMu serializes recording, so two reports sent at once by a new
// visitor do not start two visits. The deployment runs a single API process.
var visitRecordMu sync.Mutex

type VisitInput struct{ VisitorID, Path, Referrer, Ref, IP, UserAgent string }

type VisitService struct {
	db      *gorm.DB
	regions *RegionFinder
	Now     func() time.Time
}

func NewVisitService(db *gorm.DB, regions *RegionFinder) *VisitService {
	return &VisitService{db: db, regions: regions, Now: time.Now}
}

// Record stores one page view. Everything in the input comes from an anonymous
// visitor: bots, unknown pages and malformed input are dropped without error.
func (s *VisitService) Record(in VisitInput) error {
	if isBot(in.UserAgent) || !visitorIDPattern.MatchString(in.VisitorID) {
		return nil
	}
	path, err := s.publicPage(in.Path)
	if err != nil || path == "" {
		return err
	}
	linkID, err := s.linkIDByCode(in.Ref)
	if err != nil {
		return err
	}

	visitRecordMu.Lock()
	defer visitRecordMu.Unlock()
	now := s.Now().UTC()
	var last blog.Visit
	if err := s.db.Where("visitor_id = ?", in.VisitorID).Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return err
	}
	if last.ID != 0 && now.Sub(last.LastSeenAt) <= visitGap && (linkID == 0 || linkID == last.LinkID) {
		return s.continueVisit(last, path, now)
	}
	if linkID == 0 && last.LinkID != 0 {
		// The same browser is still the person who got the link.
		if linkID, err = s.existingLinkID(last.LinkID); err != nil {
			return err
		}
	}
	device, browser := parseClient(in.UserAgent)
	return s.db.Transaction(func(tx *gorm.DB) error {
		visit := blog.Visit{
			VisitorID: in.VisitorID, StartedAt: now, LastSeenAt: now, LinkID: linkID,
			ReferrerHost: cleanReferrerHost(in.Referrer), IP: in.IP, Region: s.regions.Find(in.IP),
			Device: device, Browser: browser, PageCount: 1, LastPath: path,
		}
		if err := tx.Create(&visit).Error; err != nil {
			return err
		}
		return tx.Create(&blog.VisitPage{VisitID: visit.ID, Path: path, ViewedAt: now}).Error
	})
}

func (s *VisitService) continueVisit(visit blog.Visit, path string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		changes := map[string]any{"last_seen_at": now}
		// Reloading a page is not another view.
		if path != visit.LastPath && visit.PageCount < maxVisitPages {
			changes["last_path"], changes["page_count"] = path, visit.PageCount+1
			if err := tx.Create(&blog.VisitPage{VisitID: visit.ID, Path: path, ViewedAt: now}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&blog.Visit{}).Where("id = ?", visit.ID).Updates(changes).Error
	})
}

// publicPage returns the page's path when visitors can really open it, so
// nobody can write text of their own into the records.
func (s *VisitService) publicPage(raw string) (string, error) {
	path := raw
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	if _, known := fixedPageTitles[path]; known {
		return path, nil
	}
	match := contentPagePattern.FindStringSubmatch(path)
	if match == nil {
		return "", nil
	}
	var count int64
	err := s.db.Model(contentModel(match[1])).
		Where("slug = ? AND status = ?", match[2], blog.PublicationStatusPublished).Count(&count).Error
	if err != nil || count == 0 {
		return "", err
	}
	return path, nil
}

func contentModel(section string) any {
	if section == "articles" {
		return &blog.Article{}
	}
	return &blog.CaseStudy{}
}

func (s *VisitService) linkIDByCode(code string) (uint, error) {
	if !linkCodePattern.MatchString(code) {
		return 0, nil
	}
	var link blog.VisitorLink
	err := s.db.Select("id").Where("code = ?", code).Limit(1).Find(&link).Error
	return link.ID, err
}

// existingLinkID returns 0 for a deleted link.
func (s *VisitService) existingLinkID(id uint) (uint, error) {
	var link blog.VisitorLink
	err := s.db.Select("id").Where("id = ?", id).Limit(1).Find(&link).Error
	return link.ID, err
}

// List returns visits, newest first, with the pages of each.
func (s *VisitService) List(req blogReq.VisitListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.Visit{})
	if req.LinkID != 0 {
		query = query.Where("link_id = ?", req.LinkID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var visits []blog.Visit
	if err := query.Order("id DESC").Scopes(req.Paginate()).Find(&visits).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	pages, err := s.pagesOf(visits)
	if err != nil {
		return commonRes.PageResult{}, err
	}
	names, err := s.linkNames(visits)
	if err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.Visit, len(visits))
	for i, visit := range visits {
		list[i] = blogRes.Visit{
			ID: visit.ID, StartedAt: visit.StartedAt, LastSeenAt: visit.LastSeenAt,
			Source: sourceLabel(visit.ReferrerHost, visit.Browser),
			LinkID: visit.LinkID, LinkName: names[visit.LinkID],
			Region: visit.Region, IP: visit.IP, Device: visit.Device, Browser: visit.Browser,
			Pages: pages[visit.ID],
		}
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *VisitService) pagesOf(visits []blog.Visit) (map[uint][]blogRes.VisitPage, error) {
	result := make(map[uint][]blogRes.VisitPage, len(visits))
	ids := make([]uint, len(visits))
	for i, visit := range visits {
		ids[i], result[visit.ID] = visit.ID, []blogRes.VisitPage{}
	}
	if len(ids) == 0 {
		return result, nil
	}
	var pages []blog.VisitPage
	if err := s.db.Where("visit_id IN ?", ids).Order("id ASC").Find(&pages).Error; err != nil {
		return nil, err
	}
	paths := make([]string, len(pages))
	for i, page := range pages {
		paths[i] = page.Path
	}
	titles, err := s.pageTitles(paths)
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		result[page.VisitID] = append(result[page.VisitID], blogRes.VisitPage{Path: page.Path, Title: titles[page.Path], ViewedAt: page.ViewedAt})
	}
	return result, nil
}

// pageTitles gives today's titles, also for content that is offline or deleted
// by now. A page it cannot name keeps its path.
func (s *VisitService) pageTitles(paths []string) (map[string]string, error) {
	titles := map[string]string{}
	slugs := map[string][]string{}
	for _, path := range paths {
		if _, done := titles[path]; done {
			continue
		}
		titles[path] = path
		if title, fixed := fixedPageTitles[path]; fixed {
			titles[path] = title
		} else if match := contentPagePattern.FindStringSubmatch(path); match != nil {
			slugs[match[1]] = append(slugs[match[1]], match[2])
		}
	}
	for section, wanted := range slugs {
		var rows []struct{ Slug, Title string }
		if err := s.db.Unscoped().Model(contentModel(section)).Select("slug", "title").Where("slug IN ?", wanted).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			titles["/"+section+"/"+row.Slug] = row.Title
		}
	}
	return titles, nil
}

func (s *VisitService) linkNames(visits []blog.Visit) (map[uint]string, error) {
	names := map[uint]string{}
	ids := []uint{}
	for _, visit := range visits {
		if visit.LinkID != 0 {
			ids = append(ids, visit.LinkID)
		}
	}
	if len(ids) == 0 {
		return names, nil
	}
	var links []blog.VisitorLink
	if err := s.db.Unscoped().Where("id IN ?", ids).Find(&links).Error; err != nil {
		return nil, err
	}
	for _, link := range links {
		names[link.ID] = link.Name
	}
	return names, nil
}

// Summary counts the last days, today included.
func (s *VisitService) Summary() (blogRes.VisitSummary, error) {
	now := s.Now().In(beijing)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijing)
	month := today.AddDate(0, 0, -29).UTC()
	summary := blogRes.VisitSummary{Popular: []blogRes.PopularPage{}}
	for _, period := range []struct {
		since time.Time
		count *blogRes.VisitCount
	}{
		{today.UTC(), &summary.Today},
		{today.AddDate(0, 0, -6).UTC(), &summary.Last7Days},
		{month, &summary.Last30Days},
	} {
		if err := s.db.Model(&blog.Visit{}).Where("last_seen_at >= ?", period.since).
			Distinct("visitor_id").Count(&period.count.Visitors).Error; err != nil {
			return summary, err
		}
		if err := s.db.Model(&blog.VisitPage{}).Where("viewed_at >= ?", period.since).
			Count(&period.count.Views).Error; err != nil {
			return summary, err
		}
	}

	if err := s.db.Model(&blog.VisitPage{}).Select("path", "COUNT(*) AS views").
		Where("viewed_at >= ?", month).
		Where("path LIKE ? OR path LIKE ?", "/articles/%", "/cases/%").
		Group("path").Order("views DESC").Order("path ASC").Limit(maxPopularPages).
		Find(&summary.Popular).Error; err != nil {
		return summary, err
	}
	paths := make([]string, len(summary.Popular))
	for i, page := range summary.Popular {
		paths[i] = page.Path
	}
	titles, err := s.pageTitles(paths)
	if err != nil {
		return summary, err
	}
	for i := range summary.Popular {
		summary.Popular[i].Title = titles[summary.Popular[i].Path]
	}
	return summary, nil
}
