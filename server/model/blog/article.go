package blog

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

const (
	PublicationStatusDraft     = "draft"
	PublicationStatusPublished = "published"
)

type Article struct {
	global.GVA_MODEL
	Title           string     `gorm:"size:200;not null;comment:文章标题"`
	Slug            string     `gorm:"size:120;not null;uniqueIndex;comment:公开链接标识"`
	Summary         string     `gorm:"size:1000;not null;comment:摘要"`
	ContentMarkdown string     `gorm:"type:longtext;not null;comment:Markdown正文"`
	CoverImageURL   string     `gorm:"size:1024;comment:封面受控地址"`
	SEODescription  string     `gorm:"size:300;comment:SEO描述"`
	Status          string     `gorm:"size:16;not null;default:draft;index;comment:草稿或已发布"`
	PublishedAt     *time.Time `gorm:"index;comment:公开发布时间"`
	Featured        bool       `gorm:"not null;default:false;index;comment:首页精选"`
}

func (Article) TableName() string {
	return "blog_articles"
}
