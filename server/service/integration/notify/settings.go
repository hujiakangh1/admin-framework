package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"gorm.io/gorm"
)

const maxPageURL = 500

// Service keeps the settings and sends the messages.
type Service struct {
	db     *gorm.DB
	client *http.Client // nil for the default one
}

func NewService(db *gorm.DB, client *http.Client) *Service { return &Service{db: db, client: client} }

// View is what operators see. It tells only whether the secrets are there.
type View struct {
	Enabled     bool       `json:"enabled"`
	HasWebhook  bool       `json:"hasWebhook"`
	HasSecret   bool       `json:"hasSecret"`
	PageURL     string     `json:"pageUrl"`
	LastSentAt  *time.Time `json:"lastSentAt"`
	LastError   string     `json:"lastError"` // empty after a message got through
	LastErrorAt *time.Time `json:"lastErrorAt"`
}

// Input is one change. An empty Webhook keeps the saved one. A new Webhook
// brings its own Secret, also an empty one, because every robot has another.
type Input struct {
	Enabled    bool
	Webhook    string
	Secret     string
	PageURL    string
	OperatorID uint
}

func load(db *gorm.DB) (integrationModel.HubAlertChannel, error) {
	row := integrationModel.HubAlertChannel{Channel: integrationModel.HubAlertChannelFeishu}
	err := db.Where("channel = ?", row.Channel).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return row, err
}

func (s *Service) Setting() (View, error) {
	row, err := load(s.db)
	return view(row), err
}

func view(row integrationModel.HubAlertChannel) View {
	return View{
		Enabled: row.Enabled, HasWebhook: row.WebhookEncrypted != "", HasSecret: row.SecretEncrypted != "",
		PageURL: row.PageURL, LastSentAt: row.LastSentAt, LastError: row.LastError, LastErrorAt: row.LastErrorAt,
	}
}

// apply checks in and puts it into row.
func apply(row *integrationModel.HubAlertChannel, in Input) error {
	webhook, secret := strings.TrimSpace(in.Webhook), strings.TrimSpace(in.Secret)
	pageURL := strings.TrimSpace(in.PageURL)
	if err := checkPageURL(pageURL); err != nil {
		return err
	}
	row.PageURL, row.Enabled, row.UpdatedBy = pageURL, in.Enabled, in.OperatorID
	if webhook == "" && row.WebhookEncrypted == "" && (in.Enabled || secret != "") {
		return fmt.Errorf("%w：请填写机器人地址", ErrInvalid)
	}
	if webhook == "" && secret == "" {
		return nil
	}
	codec, err := integration.NewRuntimeCodec()
	if err != nil {
		return fmt.Errorf("%w：服务器没有正确设置 INTEGRATION_SECRET_KEY", ErrInvalid)
	}
	if webhook != "" {
		if _, _, err := parseWebhook(webhook); err != nil {
			return err
		}
		if row.WebhookEncrypted, err = codec.Encrypt(webhook); err != nil {
			return err
		}
	}
	row.SecretEncrypted, err = codec.Encrypt(secret)
	return err
}

func checkPageURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		len(raw) > maxPageURL || strings.ContainsFunc(raw, unicode.IsSpace) {
		return fmt.Errorf("%w：后台链接应是以 http:// 或 https:// 开头的网址，最多 %d 个字符", ErrInvalid, maxPageURL)
	}
	return nil
}

func (s *Service) Save(in Input) (View, error) {
	var row integrationModel.HubAlertChannel
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		if row, err = load(tx); err != nil {
			return err
		}
		wasEnabled := row.Enabled
		if err := apply(&row, in); err != nil {
			return err
		}
		// Send at once with the new settings.
		row.NextTryAt = nil
		if in.Webhook != "" || in.Secret != "" {
			row.LastError, row.LastErrorAt = "", nil
		}
		if row.Enabled != wasEnabled || strings.TrimSpace(in.Webhook) != "" {
			// A new group has not heard of the present problems.
			if err := tx.Where("1 = 1").Delete(&integrationModel.HubAlertState{}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&row).Error
	})
	if err != nil {
		return View{}, err
	}
	return view(row), nil
}

// Test sends a message with the given settings without saving them.
func (s *Service) Test(ctx context.Context, in Input) error {
	row, err := load(s.db)
	if err != nil {
		return err
	}
	in.Enabled = true // a test needs a webhook
	if err := apply(&row, in); err != nil {
		return err
	}
	return s.send(ctx, row, messageHeading+"测试消息\n收到这条消息，说明群提醒可以使用。", time.Now())
}

func (s *Service) send(ctx context.Context, row integrationModel.HubAlertChannel, text string, now time.Time) error {
	codec, err := integration.NewRuntimeCodec()
	if err != nil {
		return fmt.Errorf("%w：服务器没有正确设置 INTEGRATION_SECRET_KEY", ErrSend)
	}
	webhook, err := codec.Decrypt(row.WebhookEncrypted)
	secret, secretErr := codec.Decrypt(row.SecretEncrypted)
	if err != nil || secretErr != nil {
		return fmt.Errorf("%w：无法解密机器人地址或密钥，请重新填写", ErrSend)
	}
	if row.PageURL != "" {
		text += "\n\n查看详情：" + row.PageURL
	}
	return robot{webhook: webhook, secret: secret}.send(ctx, s.client, text, now)
}
