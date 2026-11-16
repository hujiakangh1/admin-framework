package upload

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// LocalPublicPath is shared by static routing and generated object URLs.
// Legacy Windows deployments used a disk-valued local.path together with a
// URL-safe relative store-path pointing at a persistent uploads junction.
func LocalPublicPath() (string, error) {
	configured := strings.TrimSpace(global.GVA_CONFIG.Local.Path)
	store := strings.TrimSpace(global.GVA_CONFIG.Local.StorePath)
	if configured == "" {
		if prefix, err := relativePublicPath(store); err == nil {
			return prefix, nil
		}
		return "uploads/file", nil
	}
	if windowsDiskPath(configured) || strings.HasPrefix(configured, `\\`) {
		if prefix, err := relativePublicPath(store); err == nil {
			return prefix, nil
		}
		return "", errors.New("local.path 不能使用磁盘路径；请配置 URL 前缀，并将物理目录放在 local.store-path")
	}
	return validatePublicPath(configured)
}

func relativePublicPath(value string) (string, error) {
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") || windowsDiskPath(value) {
		return "", errors.New("存储目录不是相对 URL 前缀")
	}
	return validatePublicPath(value)
}

func windowsDiskPath(value string) bool {
	return len(value) >= 3 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':' && (value[2] == '/' || value[2] == '\\')
}

func validatePublicPath(value string) (string, error) {
	invalid := errors.New("local.path 必须是非空 URL 路径前缀，不能包含盘符、通配符、查询参数或路径穿越")
	if !utf8.ValidString(value) || strings.HasPrefix(value, "//") || strings.ContainsAny(value, ":*\\?#%") {
		return "", invalid
	}
	for _, ch := range value {
		if unicode.IsSpace(ch) || unicode.IsControl(ch) {
			return "", invalid
		}
	}
	clean := strings.Trim(value, "/")
	if clean == "" {
		return "", invalid
	}
	for _, segment := range strings.Split(clean, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", invalid
		}
	}
	if strings.HasPrefix(value, "/") {
		return "/" + clean, nil
	}
	return clean, nil
}
