package system

import (
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
)

func TestInferApiGroupUsesLongestPrefix(t *testing.T) {
	apis := []model.SysApi{
		{Path: "/systemTools/autoCode/create", ApiGroup: "代码生成器"},
		{Path: "/systemTools/autoPkg/create", ApiGroup: "模板配置"},
	}
	groupMap := buildApiGroupMap(apis)

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "auto code", path: "/systemTools/autoCode/list", want: "代码生成器"},
		{name: "auto package", path: "/systemTools/autoPkg/list", want: "模板配置"},
		{name: "platform fallback", path: "/systemTools/mcpStatus", want: "mcpStatus"},
		{name: "unknown second segment", path: "/custom/report/list", want: "report"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inferApiGroup(tt.path, groupMap); got != tt.want {
				t.Fatalf("inferApiGroup(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestInferApiDescription(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		method   string
		apiGroup string
		want     string
	}{
		{name: "create", path: "/systemTools/autoCode/create", method: "POST", apiGroup: "代码生成器", want: "创建代码生成器"},
		{name: "list", path: "/systemTools/autoCode/list", method: "POST", apiGroup: "代码生成器", want: "获取代码生成器列表"},
		{name: "all", path: "/systemTools/autoCode/all", method: "GET", apiGroup: "代码生成器", want: "获取启用代码生成器列表"},
		{name: "id", path: "/systemTools/autoCode/:id", method: "GET", apiGroup: "代码生成器", want: "根据ID获取代码生成器"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inferApiDescription(tt.path, tt.method, tt.apiGroup); got != tt.want {
				t.Fatalf("inferApiDescription(%q, %q, %q) = %q, want %q", tt.path, tt.method, tt.apiGroup, got, tt.want)
			}
		})
	}
}
