# 登录接口契约

登录页使用 `POST /base/captcha` 与 `POST /base/login`，响应为 `{ code, data, msg }`。

## 登录失败类型

`/base/login` 拒绝登录时 `code=7`，`msg` 为中文说明，`data.reason` 为失败类型：

| `data.reason` | 含义 | 登录页处理 |
| --- | --- | --- |
| `captcha_invalid` | 验证码错误或已过期 | 焦点移到验证码 |
| `invalid_credentials` | 用户名不存在或密码错误（两者不区分） | 清空密码并把焦点移到密码 |
| `user_disabled` | 账号被停用 | 琥珀色提示 |

- 取值定义在 `server/model/system/response/sys_user.go`，前端类型为 `web/src/types/user.ts` 的 `LoginRejection`，新增取值时两处一起改。
- 前端只按 `data.reason` 判断，不匹配 `msg` 文案；没有 `reason` 或取值未知时直接显示 `msg`。

## 登录后的跳转

凭证通过后前端还要加载菜单并打开首页。菜单或页面加载失败、角色没有可用首页时，前端会清除登录状态并留在登录页说明原因，用户可以直接重试或换账号。
