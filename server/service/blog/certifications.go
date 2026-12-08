package blog

import (
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"gorm.io/gorm"
)

func validateCertifications(db *gorm.DB, items []blog.Certification) ([]blog.Certification, error) {
	if len(items) > 50 {
		return nil, invalid("认证数量不能超过 50 条")
	}
	result := make([]blog.Certification, 0, len(items))
	for _, item := range items {
		item.Name = strings.TrimSpace(item.Name)
		item.Issuer = strings.TrimSpace(item.Issuer)
		item.CertificateNumber = strings.TrimSpace(item.CertificateNumber)
		item.IssuedOn = strings.TrimSpace(item.IssuedOn)
		item.ExpiresOn = strings.TrimSpace(item.ExpiresOn)
		item.ImageURL = strings.TrimSpace(item.ImageURL)
		item.VerificationURL = strings.TrimSpace(item.VerificationURL)
		for _, field := range []struct {
			value, label string
			max          int
		}{
			{item.Name, "认证名称", 200}, {item.Issuer, "发证机构", 200}, {item.CertificateNumber, "证书编号", 100},
			{item.ImageURL, "证书图片地址", 1024}, {item.VerificationURL, "认证验证链接", 1024},
		} {
			if err := bounded(field.value, field.max, field.label); err != nil {
				return nil, err
			}
		}
		if strings.ContainsAny(item.CertificateNumber, "\r\n\t") {
			return nil, invalid("证书编号须为单行文本")
		}
		if item.SortOrder < -100000 || item.SortOrder > 100000 {
			return nil, invalid("认证排序须在 -100000 至 100000 之间")
		}
		for _, date := range []string{item.IssuedOn, item.ExpiresOn} {
			if date == "" {
				continue
			}
			parsed, err := time.Parse("2006-01-02", date)
			if err != nil || parsed.Format("2006-01-02") != date {
				return nil, invalid("认证日期须为有效的 YYYY-MM-DD 日期")
			}
		}
		if item.IssuedOn != "" && item.ExpiresOn != "" && item.ExpiresOn < item.IssuedOn {
			return nil, invalid("认证有效期不能早于获证日期")
		}
		if item.VerificationURL != "" {
			parsed, err := url.Parse(item.VerificationURL)
			if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || strings.ContainsAny(item.VerificationURL, "\\\r\n\t") {
				return nil, invalid("认证验证链接须为 HTTPS 地址，且不能包含用户信息")
			}
			if port := parsed.Port(); port != "" {
				if _, err := strconv.ParseUint(port, 10, 16); err != nil {
					return nil, invalid("认证验证链接端口须在 0 至 65535 之间")
				}
			}
		}
		if err := validateMedia(db, item.ImageURL); err != nil {
			return nil, err
		}
		if item.IsPublic {
			if item.Name == "" || item.Issuer == "" || (item.ImageURL == "" && item.VerificationURL == "") {
				return nil, invalid("公开认证须填写名称、发证机构，并提供证书图片或验证链接")
			}
		}
		result = append(result, item)
	}
	return result, nil
}

func decodeCertifications(raw blog.LongText) ([]blog.Certification, error) {
	result := make([]blog.Certification, 0)
	if strings.TrimSpace(string(raw)) == "" {
		return result, nil
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	if result == nil {
		result = make([]blog.Certification, 0)
	}
	return result, nil
}

func publicCertifications(items []blog.Certification) []blogRes.PublicCertification {
	result := make([]blogRes.PublicCertification, 0, len(items))
	for _, item := range items {
		if !item.IsPublic {
			continue
		}
		result = append(result, blogRes.PublicCertification{
			Name: item.Name, Issuer: item.Issuer, CertificateNumber: item.CertificateNumber, IssuedOn: item.IssuedOn,
			ExpiresOn: item.ExpiresOn, ImageURL: item.ImageURL, VerificationURL: item.VerificationURL,
			SortOrder: item.SortOrder, Featured: item.Featured,
		})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].SortOrder < result[j].SortOrder })
	return result
}
