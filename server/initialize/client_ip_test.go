package initialize

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Sends a login through the real router and returns the address written to the
// login log.
func loggedLoginIP(t *testing.T, systemYAML, remoteAddr string, header http.Header) string {
	t.Helper()
	previousConfig, previousDB, previousLog := global.GVA_CONFIG, global.GVA_DB, global.GVA_LOG
	previousCache, previousRoutes, previousMode := global.BlackCache, global.GVA_ROUTERS, gin.Mode()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	// Every connection to :memory: is a new empty database.
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() {
		global.GVA_CONFIG, global.GVA_DB, global.GVA_LOG = previousConfig, previousDB, previousLog
		global.BlackCache, global.GVA_ROUTERS = previousCache, previousRoutes
		gin.SetMode(previousMode)
		_ = sqlDB.Close()
	})
	require.NoError(t, db.AutoMigrate(&system.SysLoginLog{}))
	t.Chdir(t.TempDir())
	gin.SetMode(gin.ReleaseMode)
	global.GVA_CONFIG = config.Server{}
	require.NoError(t, yaml.Unmarshal([]byte("local:\n  path: uploads\n  store-path: uploads\n"+systemYAML), &global.GVA_CONFIG))
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	global.BlackCache = local_cache.NewCache(local_cache.SetDefaultExpire(time.Minute))

	// The captcha is wrong on purpose: a refused login is logged as well.
	request := httptest.NewRequest(http.MethodPost, "/base/login", strings.NewReader(`{"username":"someone","password":"any","captcha":"0","captchaId":"none"}`))
	request.RemoteAddr = remoteAddr
	for name, values := range header {
		request.Header[name] = values
	}
	Routers().ServeHTTP(httptest.NewRecorder(), request)

	var logs []system.SysLoginLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	return logs[0].Ip
}

func TestLoginLogRecordsTheVisitorAddress(t *testing.T) {
	const (
		iis   = "127.0.0.1:50000"
		nginx = "177.7.0.11:50000"
	)
	forwarded := func(values ...string) http.Header { return http.Header{"X-Forwarded-For": values} }
	for _, tc := range []struct {
		name, systemYAML, remoteAddr string
		header                       http.Header
		want                         string
	}{
		{"IIS adds the port", "", iis, forwarded("203.0.113.7:51234"), "203.0.113.7"},
		{"IIS leaves the port out", "", iis, forwarded("203.0.113.7"), "203.0.113.7"},
		{"IIS forwards an IPv6 visitor with the port", "", iis, forwarded("[2001:db8::7]:51234"), "2001:db8::7"},
		{"IIS forwards an IPv6 visitor", "", iis, forwarded("2001:db8::7"), "2001:db8::7"},
		{"IIS reached over IPv6 loopback", "", "[::1]:50000", forwarded("203.0.113.7:51234"), "203.0.113.7"},
		{"visitor forges X-Forwarded-For", "", iis, forwarded("8.8.8.8, 203.0.113.7:51234"), "203.0.113.7"},
		{"visitor forges X-Forwarded-For, no port", "", iis, forwarded("8.8.8.8, 203.0.113.7"), "203.0.113.7"},
		{"visitor sends an unreadable X-Forwarded-For", "", iis, forwarded("unknown, 203.0.113.7:51234"), "203.0.113.7"},
		{"forged value arrives as its own header line", "", iis, forwarded("8.8.8.8", "203.0.113.7:51234"), "203.0.113.7"},
		{"visitor forges X-Real-IP", "", iis, http.Header{"X-Forwarded-For": {"203.0.113.7:51234"}, "X-Real-Ip": {"8.8.8.8"}}, "203.0.113.7"},
		{"only a forged X-Real-IP", "", iis, http.Header{"X-Real-Ip": {"8.8.8.8"}}, "127.0.0.1"},
		{"no proxy, forged header", "", "203.0.113.7:50000", forwarded("8.8.8.8"), "203.0.113.7"},
		{"configured proxy on another host", "system:\n  trusted-proxies: [177.7.0.11]\n", nginx, forwarded("203.0.113.7"), "203.0.113.7"},
		{"unknown proxy on another host", "", nginx, forwarded("8.8.8.8"), "177.7.0.11"},
		{"misspelled proxy setting still trusts this machine", "system:\n  trusted-proxies: [nginx]\n", iis, forwarded("203.0.113.7:51234"), "203.0.113.7"},
		{"misspelled proxy setting trusts nobody else", "system:\n  trusted-proxies: [nginx]\n", nginx, forwarded("8.8.8.8"), "177.7.0.11"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, loggedLoginIP(t, tc.systemYAML, tc.remoteAddr, tc.header))
		})
	}
}
