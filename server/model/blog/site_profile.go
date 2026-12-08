package blog

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type SiteProfile struct {
	global.GVA_MODEL
	BrandName             string   `gorm:"size:200;not null;default:''"`
	RoleDescription       string   `gorm:"size:300;not null;default:''"`
	HeroTitle             string   `gorm:"size:300;not null;default:''"`
	HeroSummary           LongText `gorm:"not null"`
	AvatarURL             string   `gorm:"size:1024;not null;default:''"`
	BrandLogoURL          string   `gorm:"size:1024;not null;default:''"`
	CapabilitiesJSON      LongText `gorm:"not null;default:('[]')"`
	Biography             LongText `gorm:"not null"`
	ProfessionalFocus     LongText `gorm:"not null"`
	CollaborationApproach LongText `gorm:"not null"`
	ContactChannelsJSON   LongText `gorm:"not null;default:('[]')"`
	CertificationsJSON    LongText `gorm:"not null;default:('[]')"`
}

func (SiteProfile) TableName() string { return "blog_site_profiles" }

type ContactChannel struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	IsPublic bool   `json:"isPublic"`
}

type Certification struct {
	Name              string `json:"name"`
	Issuer            string `json:"issuer"`
	CertificateNumber string `json:"certificateNumber"`
	IssuedOn          string `json:"issuedOn"`
	ExpiresOn         string `json:"expiresOn"`
	ImageURL          string `json:"imageUrl"`
	VerificationURL   string `json:"verificationUrl"`
	SortOrder         int    `json:"sortOrder"`
	IsPublic          bool   `json:"isPublic"`
	Featured          bool   `json:"featured"`
}
