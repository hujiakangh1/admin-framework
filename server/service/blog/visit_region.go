package blog

import (
	"net/netip"
	"strings"
	"sync"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
	"go.uber.org/zap"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// RegionDataPath is relative to the service's working directory. The release
// copies server/resource next to the executable.
const RegionDataPath = "resource/ip2region/ip2region_v4.xdb"

const localRegion = "内网"

// RegionFinder looks up the rough location of an IPv4 address in a local file,
// so visitor addresses are never sent anywhere.
type RegionFinder struct {
	path string
	load sync.Once
	// A Searcher keeps state between reads.
	mu       sync.Mutex
	searcher *xdb.Searcher
}

func NewRegionFinder(path string) *RegionFinder { return &RegionFinder{path: path} }

// Find returns such as "广东 深圳" or "美国", or an empty string when unknown.
func (f *RegionFinder) Find(ip string) string {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	address = address.Unmap()
	if address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() {
		return localRegion
	}
	if !address.Is4() {
		return ""
	}
	f.load.Do(f.open)
	if f.searcher == nil {
		return ""
	}
	f.mu.Lock()
	raw, err := f.searcher.Search(address.String())
	f.mu.Unlock()
	if err != nil {
		return ""
	}
	return regionName(raw)
}

func (f *RegionFinder) open() {
	content, err := xdb.LoadContentFromFile(f.path)
	if err == nil {
		f.searcher, err = xdb.NewWithBuffer(xdb.IPv4, content)
	}
	if err != nil && global.GVA_LOG != nil {
		global.GVA_LOG.Warn("读取 IP 地区数据失败，访客记录不显示地区", zap.String("path", f.path), zap.Error(err))
	}
}

// regionName shortens "中国|广东省|深圳市|电信|CN". Unknown parts are "0".
func regionName(raw string) string {
	parts := strings.Split(raw, "|")
	if len(parts) < 5 || parts[0] == "0" || parts[0] == "Reserved" {
		return ""
	}
	if parts[0] != "中国" {
		if region, err := language.ParseRegion(parts[4]); err == nil {
			if name := display.Regions(language.SimplifiedChinese).Name(region); name != "" {
				return name
			}
		}
		return parts[0]
	}
	names := []string{}
	for _, part := range parts[1:3] {
		for _, suffix := range []string{"省", "市", "特别行政区"} {
			part = strings.TrimSuffix(part, suffix)
		}
		if part != "0" && part != "" && (len(names) == 0 || names[0] != part) {
			names = append(names, part)
		}
	}
	if len(names) == 0 {
		return "中国"
	}
	return strings.Join(names, " ")
}
