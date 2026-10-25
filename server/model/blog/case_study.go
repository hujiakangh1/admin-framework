package blog

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type CaseStudy struct {
	global.GVA_MODEL
	Title                   string     `gorm:"size:200;not null;comment:案例标题"`
	Slug                    string     `gorm:"size:120;not null;uniqueIndex;comment:公开链接标识"`
	Scenario                string     `gorm:"size:300;not null;comment:行业或场景"`
	ResultSummary           string     `gorm:"size:1000;not null;comment:一句话成果"`
	PainPoints              string     `gorm:"type:longtext;not null;comment:背景与痛点"`
	Solution                string     `gorm:"type:longtext;not null;comment:解决方案"`
	TechnicalImplementation string     `gorm:"type:longtext;comment:技术实现"`
	ResultMetrics           string     `gorm:"type:longtext;not null;comment:成果指标"`
	TechnologyStackJSON     string     `gorm:"type:text;not null;default:'[]';comment:技术栈JSON"`
	CoverImageURL           string     `gorm:"size:1024;comment:封面受控地址"`
	SortOrder               int        `gorm:"not null;default:0;index;comment:升序排序"`
	Status                  string     `gorm:"size:16;not null;default:draft;index;comment:草稿或已发布"`
	PublishedAt             *time.Time `gorm:"index;comment:公开发布时间"`
	Featured                bool       `gorm:"not null;default:false;index;comment:首页精选"`
}

func (CaseStudy) TableName() string {
	return "blog_case_studies"
}
