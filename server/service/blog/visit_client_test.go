package blog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	uaChrome       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	uaEdge         = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0"
	uaMacSafari    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15"
	uaIPhoneSafari = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
	uaIPhoneWeChat = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 MicroMessenger/8.0.54(0x1800363a) NetType/WIFI Language/zh_CN"
	uaWeCom        = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/108.0.0.0 Safari/537.36 wxwork/4.1.30 MicroMessenger/7.0.1"
	uaAndroidLark  = "Mozilla/5.0 (Linux; Android 14; V2309A) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/118.0.0.0 Mobile Safari/537.36 Lark/7.30.1 LarkLocale/zh_CN"
	uaAndroidQQ    = "Mozilla/5.0 (Linux; Android 13; M2102K1C) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/109.0.0.0 MQQBrowser/6.2 Mobile Safari/537.36 V1_AND_SQ_9.0.8 QQ/9.0.8.14755"
	uaHarmony      = "Mozilla/5.0 (Phone; OpenHarmony 5.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/114.0.0.0 Safari/537.36 ArkWeb/4.1.6.1 Mobile"
	uaCubotPhone   = "Mozilla/5.0 (Linux; Android 10; CUBOT X30) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"
)

func TestIsBot(t *testing.T) {
	for _, agent := range []string{
		"",
		"Mozilla/5.0 (compatible; Baiduspider/2.0; +http://www.baidu.com/search/spider.html)",
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; Googlebot/2.1; +http://www.google.com/bot.html) Chrome/131.0.0.0 Safari/537.36",
		"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)",
		"Mozilla/5.0 (Linux; Android 5.0) AppleWebKit/537.36 (KHTML, like Gecko) Mobile Safari/537.36 (compatible; Bytespider; spider-feedback@bytedance.com)",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36",
		"curl/8.5.0",
		"python-requests/2.32.3",
	} {
		require.True(t, isBot(agent), agent)
	}
	for _, agent := range []string{uaChrome, uaIPhoneSafari, uaIPhoneWeChat, uaAndroidLark, uaCubotPhone} {
		require.False(t, isBot(agent), agent)
	}
}

func TestParseClient(t *testing.T) {
	for _, tc := range []struct{ agent, device, browser string }{
		{uaChrome, "Windows", "Chrome"},
		{uaEdge, "Windows", "Edge"},
		{uaMacSafari, "Mac", "Safari"},
		{uaIPhoneSafari, "iPhone", "Safari"},
		{uaIPhoneWeChat, "iPhone", "微信"},
		{uaWeCom, "Windows", "企业微信"},
		{uaAndroidLark, "Android", "飞书"},
		{uaAndroidQQ, "Android", "QQ"},
		{uaHarmony, "鸿蒙", "Chrome"},
		{"SomethingElse/1.0", "未知设备", "其他浏览器"},
	} {
		device, browser := parseClient(tc.agent)
		require.Equal(t, tc.device, device, tc.agent)
		require.Equal(t, tc.browser, browser, tc.agent)
	}
}

func TestSourceLabel(t *testing.T) {
	for _, tc := range []struct{ host, browser, want string }{
		{"www.baidu.com", "Chrome", "百度搜索"},
		{"m.baidu.com", "Safari", "百度搜索"},
		{"www.google.com.hk", "Chrome", "谷歌搜索"},
		{"www.zhipin.com", "Edge", "BOSS直聘"},
		{"vip.kingdee.com", "Chrome", "金蝶云社区"},
		{"notbaidu.com", "Chrome", "notbaidu.com"},
		{"blog.example.cn", "微信", "blog.example.cn"},
		{"", "微信", "微信"},
		{"", "飞书", "飞书"},
		{"", "Chrome", "直接打开"},
		{"", "", "直接打开"},
	} {
		require.Equal(t, tc.want, sourceLabel(tc.host, tc.browser), tc.host+" "+tc.browser)
	}
}

func TestCleanReferrerHost(t *testing.T) {
	require.Equal(t, "www.baidu.com", cleanReferrerHost(" WWW.Baidu.com "))
	for _, raw := range []string{"", "localhost", "https://www.baidu.com/", "a b.com", "<script>.com", "招聘.com"} {
		require.Empty(t, cleanReferrerHost(raw), raw)
	}
}
