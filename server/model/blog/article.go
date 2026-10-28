package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"time"
)

const (
	PublicationStatusDraft     = "draft"
	PublicationStatusPublished = "published"
)

type Article struct {
	global.GVA_MODEL
	Title           string     `gorm:"size:200;not null"`
	Slug            string     `gorm:"size:120;not null;uniqueIndex"`
	Summary         string     `gorm:"size:1000;not null"`
	ContentMarkdown LongText   `gorm:"not null"`
	CoverImageURL   string     `gorm:"size:1024"`
	SEODescription  string     `gorm:"size:300"`
	Status          string     `gorm:"size:16;not null;default:draft;index"`
	PublishedAt     *time.Time `gorm:"index"`
	Featured        bool       `gorm:"not null;default:false;index"`
}

func (Article) TableName() string { return "blog_articles" }
