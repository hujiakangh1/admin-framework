package blog

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRegionFinder(t *testing.T) {
	finder := NewRegionFinder(filepath.Join("..", "..", RegionDataPath))
	want := map[string]string{
		"116.25.146.177": "广东 深圳",
		"202.96.209.5":   "上海",
		"203.198.7.66":   "香港",
		"168.95.1.1":     "台湾",
		"8.8.8.8":        "美国",
		"127.0.0.1":      "内网",
		"192.168.1.2":    "内网",
		"2001:db8::1":    "",
		"::1":            "内网",
		"not-an-ip":      "",
		"":               "",
	}
	for ip, region := range want {
		require.Equal(t, region, finder.Find(ip), ip)
	}

	var group sync.WaitGroup
	for range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			for ip, region := range want {
				if got := finder.Find(ip); got != region {
					t.Errorf("%s: got %q, want %q", ip, got, region)
				}
			}
		}()
	}
	group.Wait()
}

func TestRegionFinderWithoutDataFile(t *testing.T) {
	previous := global.GVA_LOG
	core, logs := observer.New(zap.WarnLevel)
	global.GVA_LOG = zap.New(core)
	t.Cleanup(func() { global.GVA_LOG = previous })

	finder := NewRegionFinder(filepath.Join(t.TempDir(), "missing.xdb"))
	require.Empty(t, finder.Find("116.25.146.177"))
	require.Empty(t, finder.Find("202.96.209.5"))
	require.Equal(t, 1, logs.Len(), "the missing file is reported once")
}
