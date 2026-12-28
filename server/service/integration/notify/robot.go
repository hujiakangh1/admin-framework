// Package notify reports problems of the integration flows to a Feishu group.
// It only reads the flows, which know nothing about it.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// Both errors have texts for operators.
var (
	ErrInvalid = errors.New("群提醒设置错误")
	ErrSend    = errors.New("发送失败")
)

// messageHeading starts every message. A robot that checks for keywords needs
// it as one, see refusals.
const messageHeading = "【集成平台】"

const hookPath = "/open-apis/bot/v2/hook/"

// Only Feishu's own hosts, or the server could be made to call any address.
var robotHosts = []string{"open.feishu.cn", "open.larksuite.com"}

// refusals explains the error codes an operator can do something about.
var refusals = map[int]string{
	19001: "机器人地址无效，机器人可能已被移除",
	19021: "签名校验没有通过，请检查签名密钥和服务器时间",
	19022: "服务器的 IP 不在机器人的 IP 白名单里",
	19024: "机器人设置了自定义关键词，请把“集成平台”加进去",
	11232: "飞书限流，稍后会重发",
}

type robot struct{ webhook, secret string }

// parseWebhook returns the host's base address and the path of the webhook.
func parseWebhook(webhook string) (base, path string, err error) {
	u, err := url.Parse(webhook)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		!slices.Contains(robotHosts, u.Host) {
		return "", "", errWebhook
	}
	token, ok := strings.CutPrefix(u.EscapedPath(), hookPath)
	if !ok || token == "" || strings.ContainsAny(token, "/%.") {
		return "", "", errWebhook
	}
	return "https://" + u.Host, hookPath + token, nil
}

var errWebhook = fmt.Errorf("%w：机器人地址应以 https://%s%s 开头", ErrInvalid, robotHosts[0], hookPath)

// sign follows Feishu's rule: the time and the secret are the key, and the
// signed content is empty.
func sign(secret string, timestamp int64) string {
	mac := hmac.New(sha256.New, []byte(strconv.FormatInt(timestamp, 10)+"\n"+secret))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// send never puts the webhook into an error.
func (r robot) send(ctx context.Context, client *http.Client, text string, now time.Time) error {
	base, path, err := parseWebhook(r.webhook)
	if err != nil {
		return err
	}
	message := map[string]any{"msg_type": "text", "content": map[string]string{"text": text}}
	if r.secret != "" {
		message["timestamp"] = strconv.FormatInt(now.Unix(), 10)
		message["sign"] = sign(r.secret, now.Unix())
	}
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	response, err := transport.Do(ctx, client, transport.Request{
		Method: http.MethodPost, BaseURL: base, Endpoint: path, ContentType: "application/json",
		Body: bytes.NewReader(body), Operation: "feishu robot", Write: true, ErrorBody: true,
	})
	var reply struct {
		Code *int `json:"code"`
	}
	if json.Unmarshal(response.Body, &reply) == nil && reply.Code != nil && *reply.Code != 0 {
		if reason, known := refusals[*reply.Code]; known {
			return fmt.Errorf("%w：%s", ErrSend, reason)
		}
		return fmt.Errorf("%w：飞书拒绝了消息（错误码 %d）", ErrSend, *reply.Code)
	}
	switch {
	case err != nil && transport.StatusOf(err) != 0:
		return fmt.Errorf("%w：飞书返回 HTTP %d", ErrSend, transport.StatusOf(err))
	case err != nil:
		return fmt.Errorf("%w：连接飞书失败或超时，请检查服务器能否访问飞书", ErrSend)
	case reply.Code == nil:
		return fmt.Errorf("%w：无法识别飞书返回的内容", ErrSend)
	}
	return nil
}
