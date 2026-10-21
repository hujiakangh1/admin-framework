package blog

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type SiteProfile struct {
	global.GVA_MODEL
	BrandName             string `gorm:"size:200;not null;default:''"`
	RoleDescription       string `gorm:"size:300;not null;default:''"`
	HeroTitle             string `gorm:"size:300;not null;default:''"`
	HeroSummary           string `gorm:"type:text;not null"`
	AvatarURL             string `gorm:"size:1024;not null;default:''"`
	BrandLogoURL          string `gorm:"size:1024;not null;default:''"`
	CapabilitiesJSON      string `gorm:"type:text;not null;default:'[]'"`
	Biography             string `gorm:"type:longtext;not null"`
	ProfessionalFocus     string `gorm:"type:longtext;not null"`
	CollaborationApproach string `gorm:"type:longtext;not null"`
	ContactChannelsJSON   string `gorm:"type:text;not null;default:'[]'"`
}

func (SiteProfile) TableName() string {
	return "blog_site_profiles"
}

type ContactChannel struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	IsPublic bool   `json:"isPublic"`
}
