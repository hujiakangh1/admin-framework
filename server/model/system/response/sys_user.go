package response

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
)

type SysUserResponse struct {
	User system.SysUser `json:"user"`
}

type LoginResponse struct {
	User      system.SysUser `json:"user"`
	Token     string         `json:"token"`
	ExpiresAt int64          `json:"expiresAt"`
}

// 登录失败类型。前端按此选择提示与焦点，不依赖 msg 文案。
const (
	LoginCaptchaInvalid     = "captcha_invalid"
	LoginInvalidCredentials = "invalid_credentials"
	LoginUserDisabled       = "user_disabled"
)

// LoginFailure 是 /base/login 拒绝登录时的 data
type LoginFailure struct {
	Reason string `json:"reason" enums:"captcha_invalid,invalid_credentials,user_disabled"`
}
