package initialize

import (
	"net/netip"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const forwardedForHeader = "X-Forwarded-For"

// IIS runs on the same machine as the backend.
var localProxies = []string{"127.0.0.1", "::1"}

// setupClientIP makes c.ClientIP() return the visitor's address behind a
// reverse proxy. Only the machine itself and the configured proxies are
// believed, and only their X-Forwarded-For: visitors can send that header and
// X-Real-IP too, and IIS passes theirs on.
func setupClientIP(engine *gin.Engine, trustedProxies []string) {
	engine.RemoteIPHeaders = []string{forwardedForHeader}
	proxies := append(append([]string{}, localProxies...), trustedProxies...)
	if err := engine.SetTrustedProxies(proxies); err != nil {
		global.GVA_LOG.Error("system.trusted-proxies 配置有误，只信任本机代理", zap.Error(err))
		_ = engine.SetTrustedProxies(localProxies)
	}
	engine.Use(cleanForwardedFor)
}

// cleanForwardedFor removes the ports IIS can add ("203.0.113.7:51234"). Gin
// rejects such a value and falls back to the proxy's own address.
func cleanForwardedFor(c *gin.Context) {
	if values := c.Request.Header.Values(forwardedForHeader); len(values) > 0 {
		entries := strings.Split(strings.Join(values, ","), ",")
		for i, entry := range entries {
			entries[i] = withoutPort(strings.TrimSpace(entry))
		}
		c.Request.Header.Set(forwardedForHeader, strings.Join(entries, ", "))
	}
	c.Next()
}

func withoutPort(entry string) string {
	if addrPort, err := netip.ParseAddrPort(entry); err == nil {
		return addrPort.Addr().String()
	}
	return entry
}
