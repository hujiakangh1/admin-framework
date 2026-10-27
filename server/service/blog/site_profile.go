package blog

import (
	"encoding/json"
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/mail"
	"net/url"
	"strings"
)

type SiteProfileService struct{ db *gorm.DB }

func NewSiteProfileService(db *gorm.DB) *SiteProfileService { return &SiteProfileService{db: db} }
func (s *SiteProfileService) EnsureSingleton(tx *gorm.DB) (*model.SiteProfile, error) {
	profile := model.SiteProfile{GVA_MODEL: global.GVA_MODEL{ID: 1}, CapabilitiesJSON: "[]", ContactChannelsJSON: "[]"}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profile).Error; err != nil {
		return nil, err
	}
	err := tx.First(&profile, 1).Error
	return &profile, err
}
func profileAdmin(profile model.SiteProfile) (res.AdminSiteProfile, error) {
	capabilities, err := decodeStrings(profile.CapabilitiesJSON)
	if err != nil {
		return res.AdminSiteProfile{}, err
	}
	channels := []model.ContactChannel{}
	if err = json.Unmarshal([]byte(profile.ContactChannelsJSON), &channels); err != nil {
		return res.AdminSiteProfile{}, err
	}
	if channels == nil {
		channels = []model.ContactChannel{}
	}
	return res.AdminSiteProfile{ID: 1, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt, PublicSiteProfile: res.PublicSiteProfile{BrandName: profile.BrandName, RoleDescription: profile.RoleDescription, HeroTitle: profile.HeroTitle, HeroSummary: string(profile.HeroSummary), AvatarURL: profile.AvatarURL, BrandLogoURL: profile.BrandLogoURL, Capabilities: capabilities, Biography: string(profile.Biography), ProfessionalFocus: string(profile.ProfessionalFocus), CollaborationApproach: string(profile.CollaborationApproach), ContactChannels: channels}}, nil
}
func (s *SiteProfileService) GetAdmin() (res.AdminSiteProfile, error) {
	var profile *model.SiteProfile
	err := s.db.Transaction(func(tx *gorm.DB) error { var err error; profile, err = s.EnsureSingleton(tx); return err })
	if err != nil {
		return res.AdminSiteProfile{}, err
	}
	return profileAdmin(*profile)
}
func (s *SiteProfileService) GetPublic() (res.PublicSiteProfile, error) {
	// Anonymous reads never create rows. Provisioning/admin access establishes ID=1.
	var profile model.SiteProfile
	err := s.db.First(&profile, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return res.PublicSiteProfile{Capabilities: []string{}, ContactChannels: []model.ContactChannel{}}, nil
	}
	if err != nil {
		return res.PublicSiteProfile{}, err
	}
	admin, err := profileAdmin(profile)
	if err != nil {
		return res.PublicSiteProfile{}, err
	}
	public := admin.PublicSiteProfile
	public.ContactChannels = []model.ContactChannel{}
	for _, channel := range admin.ContactChannels {
		if channel.IsPublic {
			public.ContactChannels = append(public.ContactChannels, channel)
		}
	}
	return public, nil
}
func (s *SiteProfileService) Save(input req.SaveSiteProfileReq) (res.AdminSiteProfile, error) {
	invalid := invalid("联系渠道类型或内容无效")
	if len(input.ContactChannels) > 10 {
		return res.AdminSiteProfile{}, invalid
	}
	seen := map[string]bool{}
	channels := []model.ContactChannel{}
	for _, channel := range input.ContactChannels {
		channel.Label = strings.TrimSpace(channel.Label)
		channel.Value = strings.TrimSpace(channel.Value)
		key := channel.Kind + ":" + channel.Value
		if channel.Label == "" || channel.Value == "" || len(channel.Value) > 1024 || len(channel.Label) > 200 || seen[key] {
			return res.AdminSiteProfile{}, invalid
		}
		seen[key] = true
		switch channel.Kind {
		case "email":
			address, err := mail.ParseAddress(channel.Value)
			if err != nil || address.Address != channel.Value {
				return res.AdminSiteProfile{}, invalid
			}
		case "externalLink":
			parsed, err := url.Parse(channel.Value)
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || strings.ContainsAny(channel.Value, "\\\r\n") {
				return res.AdminSiteProfile{}, invalid
			}
		case "qrCode":
			if err := validateMedia(s.db, channel.Value); err != nil {
				return res.AdminSiteProfile{}, invalid
			}
		default:
			return res.AdminSiteProfile{}, invalid
		}
		channels = append(channels, channel)
	}
	for _, media := range []string{input.AvatarURL, input.BrandLogoURL} {
		if err := validateMedia(s.db, media); err != nil {
			return res.AdminSiteProfile{}, err
		}
	}
	for _, field := range []struct {
		value string
		max   int
	}{{input.BrandName, 200}, {input.RoleDescription, 300}, {input.HeroTitle, 300}, {input.HeroSummary, 5000}, {input.Biography, 100000}, {input.ProfessionalFocus, 100000}, {input.CollaborationApproach, 100000}} {
		if err := bounded(field.value, field.max, "站点资料"); err != nil {
			return res.AdminSiteProfile{}, err
		}
	}
	capabilities, err := stringArray(input.Capabilities, 20)
	if err != nil {
		return res.AdminSiteProfile{}, err
	}
	encodedCaps, _ := json.Marshal(capabilities)
	encodedContacts, _ := json.Marshal(channels)
	var profile *model.SiteProfile
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		profile, err = s.EnsureSingleton(tx)
		if err != nil {
			return err
		}
		profile.BrandName = strings.TrimSpace(input.BrandName)
		profile.RoleDescription = input.RoleDescription
		profile.HeroTitle = input.HeroTitle
		profile.HeroSummary = model.LongText(input.HeroSummary)
		profile.AvatarURL = input.AvatarURL
		profile.BrandLogoURL = input.BrandLogoURL
		profile.CapabilitiesJSON = model.LongText(encodedCaps)
		profile.Biography = model.LongText(input.Biography)
		profile.ProfessionalFocus = model.LongText(input.ProfessionalFocus)
		profile.CollaborationApproach = model.LongText(input.CollaborationApproach)
		profile.ContactChannelsJSON = model.LongText(encodedContacts)
		return tx.Save(profile).Error
	})
	if err != nil {
		return res.AdminSiteProfile{}, err
	}
	return profileAdmin(*profile)
}
