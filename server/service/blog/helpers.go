package blog

import (
	"encoding/json"
	"errors"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"gorm.io/gorm"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

type validationError struct{ message string }

func (e *validationError) Error() string { return e.message }
func invalid(message string) error       { return &validationError{message: message} }
func IsValidationError(err error) bool {
	var target *validationError
	return errors.As(err, &target)
}

func pagination(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	if page > 1000000 {
		page = 1000000
	}
	return page, size
}
func publicationTime(at *time.Time) *time.Time {
	now := time.Now().UTC()
	if at != nil {
		now = at.UTC()
	}
	return &now
}
func required(prefix string, fields ...string) error {
	missing := []string{}
	for i := 0; i < len(fields); i += 2 {
		if strings.TrimSpace(fields[i+1]) == "" {
			missing = append(missing, fields[i])
		}
	}
	if len(missing) > 0 {
		return invalid(prefix + strings.Join(missing, "、"))
	}
	return nil
}
func bounded(value string, max int, label string) error {
	if utf8.RuneCountInString(value) > max {
		return invalid(label + "超出长度限制")
	}
	return nil
}
func stringArray(values []string, max int) ([]string, error) {
	result := []string{}
	seen := map[string]bool{}
	if len(values) > max {
		return nil, invalid("条目数量超出限制")
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || utf8.RuneCountInString(value) > 300 {
			return nil, invalid("条目不能为空或过长")
		}
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result, nil
}
func decodeStrings(raw model.LongText) ([]string, error) {
	result := []string{}
	err := json.Unmarshal([]byte(raw), &result)
	if result == nil {
		result = []string{}
	}
	return result, err
}

// Only existing authenticated media-library entries may be persisted as images.
func validateMedia(db *gorm.DB, raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || strings.ContainsAny(raw, "\\\r\n") || strings.HasPrefix(raw, "//") || (parsed.IsAbs() && parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Path == "" || strings.Contains("/"+parsed.Path+"/", "/../") || strings.Contains("/"+parsed.Path+"/", "/./") {
		return invalid("请选择媒体库中的图片")
	}
	ext := strings.ToLower(path.Ext(parsed.Path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif":
	default:
		return invalid("请选择媒体库中的图片")
	}
	var count int64
	if err = db.Model(&example.ExaFileUploadAndDownload{}).Where("url = ? AND is_server_uploaded = ?", raw, true).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return invalid("请选择媒体库中的图片")
	}
	return nil
}
