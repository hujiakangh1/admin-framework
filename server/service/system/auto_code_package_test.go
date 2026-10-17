package system

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
)

func setupAutoCodeTestConfig(t *testing.T) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "../../.."))
	if err != nil {
		t.Fatalf("定位仓库根目录失败: %v", err)
	}
	previous := global.GVA_CONFIG.AutoCode
	t.Cleanup(func() {
		global.GVA_CONFIG.AutoCode = previous
	})
	global.GVA_CONFIG.AutoCode = config.Autocode{
		Root:   root,
		Server: "server",
		Web:    "web/src",
		Module: "github.com/flipped-aurora/gin-vue-admin/server",
	}
}

func Test_autoCodePackage_Create(t *testing.T) {
	if global.GVA_DB == nil {
		t.Skip("global.GVA_DB is not initialized")
	}
	type args struct {
		ctx  context.Context
		info *request.SysAutoCodePackageCreate
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "测试 package",
			args: args{
				ctx: context.Background(),
				info: &request.SysAutoCodePackageCreate{
					Template:    "package",
					PackageName: "gva",
				},
			},
			wantErr: false,
		},
		{
			name: "测试 plugin",
			args: args{
				ctx: context.Background(),
				info: &request.SysAutoCodePackageCreate{
					Template:    "plugin",
					PackageName: "gva",
				},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &autoCodePackage{}
			if err := a.Create(tt.args.ctx, tt.args.info); (err != nil) != tt.wantErr {
				t.Errorf("Create() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_autoCodePackage_templates(t *testing.T) {
	setupAutoCodeTestConfig(t)
	type args struct {
		ctx       context.Context
		entity    model.SysAutoCodePackage
		info      request.AutoCode
		isPackage bool
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "测试1",
			args: args{
				ctx: context.Background(),
				entity: model.SysAutoCodePackage{
					Desc:        "描述",
					Label:       "展示名",
					Template:    "plugin",
					PackageName: "preview",
				},
				info: request.AutoCode{
					Abbreviation:    "user",
					HumpPackageName: "user",
				},
				isPackage: false,
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &autoCodePackage{}
			gotCode, gotEnter, gotCreates, err := s.templates(tt.args.ctx, tt.args.entity, tt.args.info, tt.args.isPackage)
			if (err != nil) != tt.wantErr {
				t.Errorf("templates() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if gotCode == nil || len(gotCode) != 0 {
				t.Errorf("templates() gotCode = %v, 期望非 nil 的空 map", gotCode)
			}
			if gotEnter == nil || len(gotEnter) != 0 {
				t.Errorf("templates() gotEnter = %v, 期望非 nil 的空 map", gotEnter)
			}
			if gotCreates == nil || len(gotCreates) != 0 {
				t.Errorf("templates() gotCreates = %v, 期望非 nil 的空 map", gotCreates)
			}
		})
	}
}
