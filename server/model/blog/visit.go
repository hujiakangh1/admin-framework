package blog

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// VisitorLink is an address given to one recipient, such as "XX公司-简历".
// Deleting is soft, so earlier visits keep showing its name.
type VisitorLink struct {
	global.GVA_MODEL
	Name string `gorm:"size:50;not null"`
	Code string `gorm:"size:16;not null;uniqueIndex"`
}

func (VisitorLink) TableName() string { return "blog_visitor_links" }

// Visit is one stay of one browser on the public site.
type Visit struct {
	ID           uint      `gorm:"primarykey"`
	VisitorID    string    `gorm:"size:36;not null;index"`
	StartedAt    time.Time `gorm:"not null"`
	LastSeenAt   time.Time `gorm:"not null;index"`
	LinkID       uint      `gorm:"not null;default:0;index"`
	ReferrerHost string    `gorm:"size:255;not null;default:''"`
	IP           string    `gorm:"size:45;not null;default:''"`
	Region       string    `gorm:"size:100;not null;default:''"`
	Device       string    `gorm:"size:32;not null;default:''"`
	Browser      string    `gorm:"size:32;not null;default:''"`
	PageCount    int       `gorm:"not null;default:0"`
	LastPath     string    `gorm:"size:200;not null;default:''"`
}

func (Visit) TableName() string { return "blog_visits" }

// VisitPage is one page view. Titles are looked up when reading.
type VisitPage struct {
	ID       uint      `gorm:"primarykey"`
	VisitID  uint      `gorm:"not null;index"`
	Path     string    `gorm:"size:200;not null"`
	ViewedAt time.Time `gorm:"not null;index"`
}

func (VisitPage) TableName() string { return "blog_visit_pages" }
