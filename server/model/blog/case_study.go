package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"time"
)

type CaseStudy struct {
	global.GVA_MODEL
	Title                   string   `gorm:"size:200;not null"`
	Slug                    string   `gorm:"size:120;not null;uniqueIndex"`
	Scenario                string   `gorm:"size:300;not null"`
	ResultSummary           string   `gorm:"size:1000;not null"`
	MyRole                  string   `gorm:"size:300;not null;default:''"`
	PainPoints              LongText `gorm:"not null"`
	Solution                LongText `gorm:"not null"`
	TechnicalImplementation LongText
	ResultMetrics           LongText   `gorm:"not null"`
	TechnologyStackJSON     LongText   `gorm:"not null;default:('[]')"`
	CoverImageURL           string     `gorm:"size:1024"`
	SortOrder               int        `gorm:"not null;default:0;index"`
	Status                  string     `gorm:"size:16;not null;default:draft;index"`
	PublishedAt             *time.Time `gorm:"index"`
	Featured                bool       `gorm:"not null;default:false;index"`
}

func (CaseStudy) TableName() string { return "blog_case_studies" }
