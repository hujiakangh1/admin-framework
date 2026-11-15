package blog

import (
	"encoding/json"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"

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
	var profile blog.SiteProfile
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		entity, err := s.EnsureSingleton(tx)
		if err != nil {
			return err
		}
		profile = *entity
		return nil
	}); err != nil {
		return blogRes.AdminSiteProfile{}, err
	}
	return toAdminSiteProfile(profile)
}

func (s *SiteProfileService) Save(req blogReq.SaveSiteProfileReq) (blogRes.AdminSiteProfile, error) {
	for _, image := range []string{req.AvatarURL, req.BrandLogoURL} {
		if err := validateMedia(s.db, strings.TrimSpace(image)); err != nil {
			return blogRes.AdminSiteProfile{}, err
		}
	}
	capabilitiesJSON, err := json.Marshal(req.Capabilities)
	if err != nil {
		return blogRes.AdminSiteProfile{}, err
	}

	var profile blog.SiteProfile
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var certificationsJSON []byte
		if req.Certifications != nil {
			certifications, err := validateCertifications(tx, *req.Certifications)
			if err != nil {
				return err
			}
			certificationsJSON, err = json.Marshal(certifications)
			if err != nil {
				return err
			}
		}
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
		entity.HeroSummary = blog.LongText(req.HeroSummary)
		entity.AvatarURL = req.AvatarURL
		entity.BrandLogoURL = req.BrandLogoURL
		entity.CapabilitiesJSON = blog.LongText(capabilitiesJSON)
		entity.Biography = blog.LongText(req.Biography)
		entity.ProfessionalFocus = blog.LongText(req.ProfessionalFocus)
		entity.CollaborationApproach = blog.LongText(req.CollaborationApproach)
		entity.ContactChannelsJSON = blog.LongText(contactChannelsJSON)
		if req.Certifications != nil {
			entity.CertificationsJSON = blog.LongText(certificationsJSON)
		}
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
	var profile blog.SiteProfile
	if err := s.db.Where("id = ?", 1).First(&profile).Error; err != nil {
		return blogRes.PublicSiteProfile{}, err
	}

	return toPublicSiteProfile(profile)
}

func toPublicSiteProfile(profile blog.SiteProfile) (blogRes.PublicSiteProfile, error) {
	certifications, err := decodeCertifications(profile.CertificationsJSON)
	if err != nil {
		return blogRes.PublicSiteProfile{}, err
	}
	capabilities := make([]string, 0)
	if err := json.Unmarshal([]byte(profile.CapabilitiesJSON), &capabilities); err != nil {
		return blogRes.PublicSiteProfile{}, err
	}
	if capabilities == nil {
		capabilities = make([]string, 0)
	}

	channels := make([]blog.ContactChannel, 0)
	if err := json.Unmarshal([]byte(profile.ContactChannelsJSON), &channels); err != nil {
		return blogRes.PublicSiteProfile{}, err
	}

	publicChannels := make([]blog.ContactChannel, 0, len(channels))
	for _, channel := range channels {
		if channel.IsPublic {
			publicChannels = append(publicChannels, channel)
		}
	}

	return blogRes.PublicSiteProfile{
		BrandName:             profile.BrandName,
		RoleDescription:       profile.RoleDescription,
		HeroTitle:             profile.HeroTitle,
		HeroSummary:           string(profile.HeroSummary),
		AvatarURL:             profile.AvatarURL,
		BrandLogoURL:          profile.BrandLogoURL,
		Capabilities:          capabilities,
		Biography:             string(profile.Biography),
		ProfessionalFocus:     string(profile.ProfessionalFocus),
		CollaborationApproach: string(profile.CollaborationApproach),
		ContactChannels:       publicChannels,
		Certifications:        publicCertifications(certifications),
	}, nil
}

func (s *SiteProfileService) EnsureSingleton(tx *gorm.DB) (*blog.SiteProfile, error) {
	if tx == nil {
		return nil, errors.New("database is required")
	}

	profile := blog.SiteProfile{GVA_MODEL: global.GVA_MODEL{ID: 1}}
	// Insert first to serialize initial writers without acquiring competing gap
	// locks. The unscoped locking read then sees the current row, including a
	// soft-deleted singleton under MySQL REPEATABLE READ.
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&profile).Error; err != nil {
		return nil, err
	}
	if err := tx.Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", 1).First(&profile).Error; err != nil {
		return nil, err
	}
	if profile.DeletedAt.Valid {
		if err := tx.Unscoped().Model(&profile).Update("deleted_at", nil).Error; err != nil {
			return nil, err
		}
		profile.DeletedAt.Valid = false
		profile.DeletedAt.Time = time.Time{}
	}
	return &profile, nil
}

func toAdminSiteProfile(profile blog.SiteProfile) (blogRes.AdminSiteProfile, error) {
	certifications, err := decodeCertifications(profile.CertificationsJSON)
	if err != nil {
		return blogRes.AdminSiteProfile{}, err
	}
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
			HeroSummary:           string(profile.HeroSummary),
			AvatarURL:             profile.AvatarURL,
			BrandLogoURL:          profile.BrandLogoURL,
			Capabilities:          capabilities,
			Biography:             string(profile.Biography),
			ProfessionalFocus:     string(profile.ProfessionalFocus),
			CollaborationApproach: string(profile.CollaborationApproach),
			ContactChannels:       channels,
		},
		ID:             profile.ID,
		Certifications: certifications,
		CreatedAt:      profile.CreatedAt,
		UpdatedAt:      profile.UpdatedAt,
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
	if err := validateMedia(db, value); err != nil {
		if IsValidationError(err) {
			return errInvalidContactChannel
		}
		return err
	}
	if strings.HasPrefix(strings.ToLower(value), "data:") {
		return errInvalidContactChannel
	}

	var media example.ExaFileUploadAndDownload
	err := db.Where("url = ? AND is_server_uploaded = ?", value, true).First(&media).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errInvalidContactChannel
	}
	if err != nil {
		return err
	}
	return nil
}
