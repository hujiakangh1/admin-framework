package upload

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/stretchr/testify/require"
)

func TestLocalUploadAndThumbnailUseURLPrefix(t *testing.T) {
	for _, tc := range []struct{ name, prefix, store, want string }{
		{"legacy Windows production", "X:/example/data/uploads", "uploads", "uploads"},
		{"legacy Windows backslashes", `X:\example\data\uploads`, "uploads", "uploads"},
		{"relative URL prefix and physical directory", "uploads/file", "", "uploads/file"},
		{"leading and trailing slash", "/media/uploads/", "", "/media/uploads"},
		{"empty prefix with relative storage", "", "uploads", "uploads"},
		{"empty prefix with absolute storage", "", "", "uploads/file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := global.GVA_CONFIG
			t.Cleanup(func() { global.GVA_CONFIG = original })
			t.Chdir(t.TempDir())
			global.GVA_CONFIG.Local.Path = tc.prefix
			global.GVA_CONFIG.Local.StorePath = tc.store
			if tc.store == "" {
				global.GVA_CONFIG.Local.StorePath = filepath.Join(t.TempDir(), "public")
			}
			global.GVA_CONFIG.Local.PrivatePath = filepath.Join(t.TempDir(), "private")
			url, key, err := (&Local{}).UploadFile(uploadHeader(t, "image.png", raster(t, 8, 4)))
			require.NoError(t, err)
			require.Equal(t, tc.want+"/"+key, url)
			thumbnailKey, thumbnailURL, err := GenerateThumbnail(key, false)
			require.NoError(t, err)
			require.Equal(t, tc.want+"/"+thumbnailKey, thumbnailURL)
		})
	}
}

func TestLocalUploadRejectsInvalidURLPrefixBeforeWriting(t *testing.T) {
	for _, prefix := range []string{"uploads/:name", "uploads/*file", "https://example.test/uploads", "//example.test/uploads", "uploads/../private", "uploads//file", "uploads?x=1", "uploads#fragment", "uploads/%2e%2e", "uploads image", "/", `uploads\images`, "X:/legacy/uploads"} {
		t.Run(strings.ReplaceAll(prefix, "/", "_"), func(t *testing.T) {
			original := global.GVA_CONFIG
			t.Cleanup(func() { global.GVA_CONFIG = original })
			global.GVA_CONFIG.Local.Path = prefix
			global.GVA_CONFIG.Local.StorePath = filepath.Join(t.TempDir(), "public")
			global.GVA_CONFIG.Local.PrivatePath = filepath.Join(t.TempDir(), "private")
			_, _, err := (&Local{}).UploadFile(uploadHeader(t, "image.png", raster(t, 1, 1)))
			require.ErrorContains(t, err, "local.path")
			_, err = os.Stat(global.GVA_CONFIG.Local.StorePath)
			require.True(t, os.IsNotExist(err), "invalid public prefixes must not publish any files")
		})
	}
}
