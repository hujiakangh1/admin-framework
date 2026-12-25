package blog_test

import (
	"encoding/xml"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/router/blog"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type iisCondition struct {
	Input   string `xml:"input,attr"`
	Pattern string `xml:"pattern,attr"`
	Negate  bool   `xml:"negate,attr"`
}

type iisRule struct {
	Name  string `xml:"name,attr"`
	Match struct {
		URL        string `xml:"url,attr"`
		IgnoreCase string `xml:"ignoreCase,attr"`
	} `xml:"match"`
	Conditions []iisCondition `xml:"conditions>add"`
	Variables  []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"serverVariables>set"`
	Action struct {
		Type string `xml:"type,attr"`
		URL  string `xml:"url,attr"`
	} `xml:"action"`
}

// route follows the rules the way IIS does for an HTTPS request to a path that
// is not a file on disk, and returns the matching rule and the rewritten address.
func route(rules []iisRule, method, path string) (string, string) {
	for _, rule := range rules {
		pattern := rule.Match.URL
		if rule.Match.IgnoreCase != "false" {
			pattern = "(?i)" + pattern
		}
		match := regexp.MustCompile(pattern).FindStringSubmatch(strings.TrimPrefix(path, "/"))
		if match == nil {
			continue
		}
		applies := true
		for _, condition := range rule.Conditions {
			input, known := map[string]string{"{HTTPS}": "on", "{REQUEST_URI}": path, "{REQUEST_METHOD}": method}[condition.Input]
			if known && regexp.MustCompile("(?i)"+condition.Pattern).MatchString(input) == condition.Negate {
				applies = false
			}
		}
		if !applies {
			continue
		}
		target := rule.Action.URL
		for i, group := range match {
			target = strings.ReplaceAll(target, "{R:"+string(rune('0'+i))+"}", group)
		}
		return rule.Name, target
	}
	return "", ""
}

func TestIISSendsContentPagesToTheBackend(t *testing.T) {
	data, err := os.ReadFile("../../../deploy/iis/web.config")
	if os.IsNotExist(err) {
		t.Skip("deploy/ is not part of this build copy")
	}
	require.NoError(t, err)
	var config struct {
		Rules []iisRule `xml:"system.webServer>rewrite>rules>rule"`
	}
	require.NoError(t, xml.Unmarshal(data, &config))

	const backend = "http://127.0.0.1:8888"
	for _, tc := range []struct{ method, path, rule, target string }{
		{"GET", "/articles/bos-plugin-v2", "Blog-Pages", backend + "/public/pages/articles/bos-plugin-v2"},
		{"GET", "/articles/bos-plugin/", "Blog-Pages", backend + "/public/pages/articles/bos-plugin"},
		{"GET", "/cases/erp2026", "Blog-Pages", backend + "/public/pages/cases/erp2026"},
		{"GET", "/sitemap.xml", "Blog-Sitemap", backend + "/public/sitemap.xml"},
		{"GET", "/api/public/articles/bos-plugin", "Api-Proxy", backend + "/public/articles/bos-plugin"},
		// Everything else is still served from the release folder.
		{"GET", "/", "SPA-Fallback", "/index.html"},
		{"GET", "/articles", "SPA-Fallback", "/index.html"},
		{"GET", "/cases/", "SPA-Fallback", "/index.html"},
		{"GET", "/articles/Bos-Plugin", "SPA-Fallback", "/index.html"},
		{"GET", "/articles/a/b", "SPA-Fallback", "/index.html"},
		{"GET", "/articles/%2e%2e", "SPA-Fallback", "/index.html"},
		{"GET", "/layout/articles/bos-plugin", "SPA-Fallback", "/index.html"},
		{"GET", "/old/sitemap.xml", "SPA-Fallback", "/index.html"},
		{"HEAD", "/articles/bos-plugin", "SPA-Fallback", "/index.html"},
	} {
		rule, target := route(config.Rules, tc.method, tc.path)
		require.Equal(t, tc.rule, rule, tc.method+" "+tc.path)
		require.Equal(t, tc.target, target, tc.method+" "+tc.path)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	(&blog.RouterGroup{}).InitBlogRouter(engine.Group(""), engine.Group(""))
	registered := map[string]bool{}
	for _, item := range engine.Routes() {
		registered[item.Method+" "+item.Path] = true
	}
	for _, path := range []string{"/public/pages/articles/:slug", "/public/pages/cases/:slug", "/public/sitemap.xml"} {
		require.True(t, registered["GET "+path], path)
	}
	for _, rule := range config.Rules {
		if strings.HasPrefix(rule.Name, "Blog-") {
			require.Len(t, rule.Variables, 2, rule.Name)
			require.Equal(t, "HTTP_X_FORWARDED_HOST={HTTP_HOST}", rule.Variables[0].Name+"="+rule.Variables[0].Value)
			require.Equal(t, "HTTP_X_FORWARDED_PROTO=https", rule.Variables[1].Name+"="+rule.Variables[1].Value)
		}
	}
}
