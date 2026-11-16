package initialize

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// Exercise the real router initialization used by RunServer, with production-
// shaped local settings and no external database, service, or fixed-port access.
func TestProductionUploadStartupSmoke(t *testing.T) {
	for _, tc := range []struct {
		name, localYAML, prefix string
		absoluteStore           bool
	}{
		{"legacy production drive-valued path", "local:\n  path: X:/example/data/uploads\n  store-path: uploads\n", "/uploads", false},
		{"corrected production configuration", "local:\n  path: uploads\n  store-path: uploads\n", "/uploads", false},
		{"absolute disk root with independent URL", "local:\n  path: /media/uploads\n", "/media/uploads", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previousConfig, previousDB, previousLog := global.GVA_CONFIG, global.GVA_DB, global.GVA_LOG
			previousRoutes, previousMode := global.GVA_ROUTERS, gin.Mode()
			t.Cleanup(func() {
				global.GVA_CONFIG, global.GVA_DB, global.GVA_LOG = previousConfig, previousDB, previousLog
				global.GVA_ROUTERS = previousRoutes
				gin.SetMode(previousMode)
			})
			root := t.TempDir()
			t.Chdir(root)
			global.GVA_CONFIG = config.Server{}
			require.NoError(t, yaml.Unmarshal([]byte(tc.localYAML), &global.GVA_CONFIG))
			if tc.absoluteStore {
				global.GVA_CONFIG.Local.StorePath = filepath.Join(root, "uploads")
			}
			global.GVA_CONFIG.Local.PrivatePath = filepath.Join(root, "private-uploads")
			global.GVA_DB, global.GVA_LOG = nil, zap.NewNop()
			gin.SetMode(gin.ReleaseMode)
			require.NoError(t, os.MkdirAll(global.GVA_CONFIG.Local.StorePath, 0o700))
			require.NoError(t, os.MkdirAll(global.GVA_CONFIG.Local.PrivatePath, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(global.GVA_CONFIG.Local.StorePath, "smoke.txt"), []byte("public-smoke"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(global.GVA_CONFIG.Local.PrivatePath, "secret.txt"), []byte("private-smoke"), 0o600))
			var router *gin.Engine
			require.NotPanics(t, func() { router = Routers() })
			for _, request := range []struct {
				path, content string
				code          int
			}{
				{"/health", "\"ok\"", http.StatusOK},
				{tc.prefix + "/smoke.txt", "public-smoke", http.StatusOK},
				{"/private-uploads/secret.txt", "", http.StatusNotFound},
			} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, request.path, nil))
				require.Equal(t, request.code, response.Code)
				if request.content != "" {
					require.Equal(t, request.content, response.Body.String())
				}
				require.NotContains(t, response.Body.String(), "private-smoke")
			}
		})
	}
}
