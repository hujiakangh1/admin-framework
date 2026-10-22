package blog

import (
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"os"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	example "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errInvalidContactChannel = errors.New("联系渠道类型或内容无效")

var validContactChannelKinds = map[string]bool{
	"email":        true,
	"qrCode":       true,
	"externalLink": true,
}

type SiteProfileService struct{ db *gorm.DB }

func NewSiteProfileService(db *gorm.DB) *SiteProfileService {
	return &SiteProfileService{db: db}
}

func (s *SiteProfileService) GetAdmin() (blogRes.AdminSiteProfile, error) {
	profile, err := s.EnsureSingleton(s.db)
	if err != nil {
		return blogRes.AdminSiteProfile{}, err
	}
	return toAdminSiteProfile(*profile)
}

func (s *SiteProfileService) Save(req blogReq.SaveSiteProfileReq) (blogRes.AdminSiteProfile, error) {
	capabilitiesJSON, err := json.Marshal(req.Capabilities)
	if err != nil {
		return blogRes.AdminSiteProfile{}, err
	}

	var profile blog.SiteProfile
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := validateContactChannels(tx, req.ContactChannels); err != nil {
			return err
		}
		contactChannelsJSON, err := json.Marshal(req.ContactChannels)
		if err != nil {
			return err
		}

		entity, err := s.EnsureSingleton(tx)
		if err != nil {
			return err
		}

		entity.BrandName = req.BrandName
		entity.RoleDescription = req.RoleDescription
		entity.HeroTitle = req.HeroTitle
		entity.HeroSummary = req.HeroSummary
		entity.AvatarURL = req.AvatarURL
		entity.BrandLogoURL = req.BrandLogoURL
		entity.CapabilitiesJSON = string(capabilitiesJSON)
		entity.Biography = req.Biography
		entity.ProfessionalFocus = req.ProfessionalFocus
		entity.CollaborationApproach = req.CollaborationApproach
		entity.ContactChannelsJSON = string(contactChannelsJSON)
		if err := tx.Save(entity).Error; err != nil {
			return err
		}

		profile = *entity
		return nil
	})
	if err != nil {
		return blogRes.AdminSiteProfile{}, err
	}

	return toAdminSiteProfile(profile)
}

func (s *SiteProfileService) GetPublic() (blogRes.PublicSiteProfile, error) {
	admin, err := s.GetAdmin()
	if err != nil {
		return blogRes.PublicSiteProfile{}, err
	}

	public := admin.PublicSiteProfile
	public.ContactChannels = make([]blog.ContactChannel, 0, len(admin.ContactChannels))
	for _, channel := range admin.ContactChannels {
		if channel.IsPublic {
			public.ContactChannels = append(public.ContactChannels, channel)
		}
	}
	return public, nil
}

func (s *SiteProfileService) EnsureSingleton(tx *gorm.DB) (*blog.SiteProfile, error) {
	if tx == nil {
		return nil, errors.New("database is required")
	}

	profile := blog.SiteProfile{GVA_MODEL: global.GVA_MODEL{ID: 1}}
	// Insert first to serialize initial writers without acquiring competing gap
	// locks. A locking read then sees the current row, not an older MySQL
	// REPEATABLE READ snapshot established by contact validation.
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profile).Error; err != nil {
		return nil, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", 1).First(&profile).Error; err != nil {
		return nil, err
	}
	return &profile, nil
}

func toAdminSiteProfile(profile blog.SiteProfile) (blogRes.AdminSiteProfile, error) {
	capabilities := make([]string, 0)
	if err := json.Unmarshal([]byte(profile.CapabilitiesJSON), &capabilities); err != nil {
		return blogRes.AdminSiteProfile{}, err
	}
	if capabilities == nil {
		capabilities = make([]string, 0)
	}

	channels := make([]blog.ContactChannel, 0)
	if err := json.Unmarshal([]byte(profile.ContactChannelsJSON), &channels); err != nil {
		return blogRes.AdminSiteProfile{}, err
	}
	if channels == nil {
		channels = make([]blog.ContactChannel, 0)
	}

	return blogRes.AdminSiteProfile{
		PublicSiteProfile: blogRes.PublicSiteProfile{
			BrandName:             profile.BrandName,
			RoleDescription:       profile.RoleDescription,
			HeroTitle:             profile.HeroTitle,
			HeroSummary:           profile.HeroSummary,
			AvatarURL:             profile.AvatarURL,
			BrandLogoURL:          profile.BrandLogoURL,
			Capabilities:          capabilities,
			Biography:             profile.Biography,
			ProfessionalFocus:     profile.ProfessionalFocus,
			CollaborationApproach: profile.CollaborationApproach,
			ContactChannels:       channels,
		},
		ID:        profile.ID,
		CreatedAt: profile.CreatedAt,
		UpdatedAt: profile.UpdatedAt,
	}, nil
}

func validateContactChannels(db *gorm.DB, channels []blog.ContactChannel) error {
	if len(channels) > 10 {
		return errInvalidContactChannel
	}

	seen := make(map[string]struct{}, len(channels))
	for index := range channels {
		channel := &channels[index]
		channel.Kind = strings.TrimSpace(channel.Kind)
		channel.Label = strings.TrimSpace(channel.Label)
		channel.Value = strings.TrimSpace(channel.Value)
		if !validContactChannelKinds[channel.Kind] || channel.Label == "" || channel.Value == "" {
			return errInvalidContactChannel
		}

		key := channel.Kind + "\x00" + channel.Value
		if _, ok := seen[key]; ok {
			return errInvalidContactChannel
		}
		seen[key] = struct{}{}

		switch channel.Kind {
		case "email":
			if _, err := mail.ParseAddress(channel.Value); err != nil {
				return errInvalidContactChannel
			}
		case "externalLink":
			parsed, err := url.Parse(channel.Value)
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
				return errInvalidContactChannel
			}
		case "qrCode":
			if err := validatePickerManagedQRCode(db, channel.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePickerManagedQRCode(db *gorm.DB, value string) error {
	if strings.HasPrefix(strings.ToLower(value), "data:") {
		return errInvalidContactChannel
	}

	var media example.ExaFileUploadAndDownload
	err := db.Where("url = ?", value).First(&media).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errInvalidContactChannel
	}
	if err != nil {
		return err
	}

	// Imported rows can forge every media field. Only accept a picker URL that
	// resolves to an existing regular file under the configured local store.
	// Cloud objects cannot be verified from this table and are rejected.
	key := media.Key
	local := global.GVA_CONFIG.Local
	if key == "" || strings.ContainsAny(key, `/\\`) || key == "." || key == ".." || local.Path == "" || local.StorePath == "" || value != local.Path+"/"+key {
		return errInvalidContactChannel
	}
	root, err := os.OpenRoot(local.StorePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errInvalidContactChannel
		}
		return err
	}
	defer root.Close()
	info, err := root.Stat(key)
	if errors.Is(err, os.ErrNotExist) {
		return errInvalidContactChannel
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errInvalidContactChannel
	}
	return nil
}
