package system

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/songzhibin97/gkit/cache/local_cache"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const loginTestPassword = "right-password"

func setupLoginTest(t *testing.T) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	// Every connection to :memory: is a new empty database.
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&system.SysUser{}, &system.SysAuthority{}, &system.SysBaseMenu{}, &system.SysLoginLog{}))
	disabled := system.SysUser{Username: "disabled", Password: utils.BcryptHash(loginTestPassword), Enable: 2}
	require.NoError(t, db.Create(&disabled).Error)

	oldDB, oldLog, oldCache, oldCaptcha := global.GVA_DB, global.GVA_LOG, global.BlackCache, global.GVA_CONFIG.Captcha
	global.GVA_DB = db
	global.GVA_LOG = zap.NewNop()
	global.BlackCache = local_cache.NewCache(local_cache.SetDefaultExpire(time.Minute))
	global.GVA_CONFIG.Captcha.OpenCaptcha = 0
	global.GVA_CONFIG.Captcha.OpenCaptchaTimeOut = 60
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG, global.BlackCache, global.GVA_CONFIG.Captcha = oldDB, oldLog, oldCache, oldCaptcha
		_ = sqlDB.Close()
	})
}

func TestLoginFailureTellsTheReason(t *testing.T) {
	tests := []struct {
		name, username, captcha, reason, msg string
	}{
		{"wrong captcha", "disabled", "000000", "captcha_invalid", "验证码错误"},
		{"unknown user", "nobody", "123456", "invalid_credentials", "用户名不存在或者密码错误"},
		{"disabled user", "disabled", "123456", "user_disabled", "用户被禁止登录"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupLoginTest(t)
			require.NoError(t, store.Set("login-test", "123456"))
			body, err := json.Marshal(systemReq.Login{
				Username: tt.username, Password: loginTestPassword, Captcha: tt.captcha, CaptchaId: "login-test",
			})
			require.NoError(t, err)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/base/login", bytes.NewReader(body))

			(&BaseApi{}).Login(c)

			var res struct {
				Code int `json:"code"`
				Data struct {
					Reason string `json:"reason"`
				} `json:"data"`
				Msg string `json:"msg"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			require.Equal(t, 7, res.Code)
			require.Equal(t, tt.reason, res.Data.Reason)
			require.Equal(t, tt.msg, res.Msg)
		})
	}
}
