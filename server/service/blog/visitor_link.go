package blog

import (
	"crypto/rand"
	"math/big"
	"regexp"
	"strings"
	"unicode"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"gorm.io/gorm"
)

const (
	maxVisitorLinks = 200
	linkCodeLength  = 8
	// Without letters and digits that look alike, for links on paper.
	linkCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
)

var linkCodePattern = regexp.MustCompile(`^[a-z2-9]{8}$`)

type VisitorLinkService struct{ db *gorm.DB }

func NewVisitorLinkService(db *gorm.DB) *VisitorLinkService { return &VisitorLinkService{db: db} }

// List returns all links, newest first, with the visits still on record.
func (s *VisitorLinkService) List() ([]blogRes.VisitorLink, error) {
	var links []blog.VisitorLink
	if err := s.db.Order("id DESC").Find(&links).Error; err != nil {
		return nil, err
	}
	var totals []struct {
		LinkID uint
		Visits int64
		LastID uint
	}
	if err := s.db.Model(&blog.Visit{}).Select("link_id", "COUNT(*) AS visits", "MAX(id) AS last_id").
		Where("link_id <> 0").Group("link_id").Find(&totals).Error; err != nil {
		return nil, err
	}
	lastIDs := make([]uint, len(totals))
	for i, total := range totals {
		lastIDs[i] = total.LastID
	}
	latest := map[uint]blog.Visit{}
	if len(lastIDs) > 0 {
		var visits []blog.Visit
		if err := s.db.Where("id IN ?", lastIDs).Find(&visits).Error; err != nil {
			return nil, err
		}
		for _, visit := range visits {
			latest[visit.LinkID] = visit
		}
	}
	counts := map[uint]int64{}
	for _, total := range totals {
		counts[total.LinkID] = total.Visits
	}
	list := make([]blogRes.VisitorLink, len(links))
	for i, link := range links {
		list[i] = toVisitorLink(link)
		list[i].Visits = counts[link.ID]
		if visit, ok := latest[link.ID]; ok {
			list[i].LastVisitAt = &visit.LastSeenAt
		}
	}
	return list, nil
}

// Save creates a link, or renames one. The code never changes: it is already
// on somebody's resume.
func (s *VisitorLinkService) Save(req blogReq.SaveVisitorLinkReq) (blogRes.VisitorLink, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return blogRes.VisitorLink{}, invalid("请填写名字，例如“XX公司-简历”")
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return blogRes.VisitorLink{}, invalid("名字不能换行")
	}
	if err := bounded(name, 50, "名字"); err != nil {
		return blogRes.VisitorLink{}, err
	}
	var link blog.VisitorLink
	if req.ID != 0 {
		if err := s.db.First(&link, req.ID).Error; err != nil {
			return blogRes.VisitorLink{}, err
		}
		link.Name = name
		return toVisitorLink(link), s.db.Model(&link).Update("name", name).Error
	}
	var count int64
	if err := s.db.Model(&blog.VisitorLink{}).Count(&count).Error; err != nil {
		return blogRes.VisitorLink{}, err
	}
	if count >= maxVisitorLinks {
		return blogRes.VisitorLink{}, invalid("专属链接最多 200 个，请先删除不用的")
	}
	var err error
	for range 3 {
		link = blog.VisitorLink{Name: name}
		if link.Code, err = newLinkCode(); err != nil {
			return blogRes.VisitorLink{}, err
		}
		if err = s.db.Create(&link).Error; !isDuplicateKeyError(err) {
			break
		}
	}
	if err != nil {
		return blogRes.VisitorLink{}, err
	}
	return toVisitorLink(link), nil
}

// Delete stops recognizing the code. Its earlier visits stay.
func (s *VisitorLinkService) Delete(id uint) error {
	return s.db.Delete(&blog.VisitorLink{}, id).Error
}

func toVisitorLink(link blog.VisitorLink) blogRes.VisitorLink {
	return blogRes.VisitorLink{ID: link.ID, Name: link.Name, Code: link.Code, CreatedAt: link.CreatedAt}
}

func newLinkCode() (string, error) {
	code := make([]byte, linkCodeLength)
	for i := range code {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(linkCodeAlphabet))))
		if err != nil {
			return "", err
		}
		code[i] = linkCodeAlphabet[n.Int64()]
	}
	return string(code), nil
}
