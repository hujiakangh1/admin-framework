package blog

import (
	"regexp"
	"strings"
)

const (
	unknownDevice  = "未知设备"
	unknownBrowser = "其他浏览器"
	directSource   = "直接打开"
)

var botPattern = regexp.MustCompile(`bot|spider|crawl|slurp|headless|phantomjs|lighthouse|facebookexternalhit|scrapy|curl/|wget/|python|go-http-client|java/|okhttp|axios/|node-fetch`)

// isBot reports search engines and scripts by the name they give themselves.
func isBot(userAgent string) bool {
	// Cubot is a phone brand.
	agent := strings.ReplaceAll(strings.ToLower(userAgent), "cubot", "")
	return strings.TrimSpace(agent) == "" || botPattern.MatchString(agent)
}

type agentName struct{ mark, name string }

// The first match wins: a user agent names every browser it is compatible
// with, so the most specific marks come first.
var (
	deviceNames = []agentName{
		{"iphone", "iPhone"},
		{"ipad", "iPad"},
		{"harmony", "鸿蒙"},
		{"android", "Android"},
		{"windows", "Windows"},
		{"macintosh", "Mac"},
		{"cros", "ChromeOS"},
		{"linux", "Linux"},
	}
	appNames = []agentName{
		{"wxwork", "企业微信"},
		{"micromessenger", "微信"},
		{"lark/", "飞书"},
		{"feishu", "飞书"},
		{"dingtalk", "钉钉"},
		{" qq/", "QQ"},
		{"weibo", "微博"},
		{"alipayclient", "支付宝"},
		{"baiduboxapp", "百度"},
	}
	browserNames = []agentName{
		{"edg", "Edge"},
		{"opr/", "Opera"},
		{"qqbrowser", "QQ浏览器"},
		{"ucbrowser", "UC浏览器"},
		{"huaweibrowser", "华为浏览器"},
		{"miuibrowser", "小米浏览器"},
		{"samsungbrowser", "三星浏览器"},
		{"firefox", "Firefox"},
		{"fxios", "Firefox"},
		{"chrome", "Chrome"},
		{"crios", "Chrome"},
		{"safari", "Safari"},
	}
)

// parseClient names the device and the browser, or the chat app whose built-in
// browser was used.
func parseClient(userAgent string) (device, browser string) {
	agent := strings.ToLower(userAgent)
	device = firstMatch(deviceNames, agent, unknownDevice)
	browser = firstMatch(appNames, agent, "")
	if browser == "" {
		browser = firstMatch(browserNames, agent, unknownBrowser)
	}
	return device, browser
}

func firstMatch(names []agentName, agent, fallback string) string {
	for _, item := range names {
		if strings.Contains(agent, item.mark) {
			return item.name
		}
	}
	return fallback
}

var sourceSites = []struct{ domain, name string }{
	{"baidu.com", "百度搜索"},
	{"bing.com", "必应搜索"},
	{"sogou.com", "搜狗搜索"},
	{"so.com", "360搜索"},
	{"sm.cn", "神马搜索"},
	{"github.com", "GitHub"},
	{"gitee.com", "Gitee"},
	{"zhipin.com", "BOSS直聘"},
	{"liepin.com", "猎聘"},
	{"zhaopin.com", "智联招聘"},
	{"51job.com", "前程无忧"},
	{"lagou.com", "拉勾"},
	{"maimai.cn", "脉脉"},
	{"linkedin.com", "领英"},
	{"kingdee.com", "金蝶云社区"},
	{"mp.weixin.qq.com", "微信公众号"},
	{"zhihu.com", "知乎"},
	{"csdn.net", "CSDN"},
	{"juejin.cn", "掘金"},
	{"cnblogs.com", "博客园"},
	{"weibo.com", "微博"},
}

var googleHost = regexp.MustCompile(`(^|\.)google\.[a-z]{2,3}(\.[a-z]{2})?$`)

// sourceLabel names where a visit came from. Chat apps send no referrer, so
// the app itself is the best answer then.
func sourceLabel(referrerHost, browser string) string {
	if referrerHost == "" {
		for _, app := range appNames {
			if app.name == browser {
				return browser
			}
		}
		return directSource
	}
	if googleHost.MatchString(referrerHost) {
		return "谷歌搜索"
	}
	for _, site := range sourceSites {
		if referrerHost == site.domain || strings.HasSuffix(referrerHost, "."+site.domain) {
			return site.name
		}
	}
	return referrerHost
}

var hostPattern = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)

// cleanReferrerHost keeps only a plain domain name. The value comes from the
// visitor.
func cleanReferrerHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	if len(host) > 253 || !hostPattern.MatchString(host) {
		return ""
	}
	return host
}
