package integration

import "time"

// HubAlertChannelFeishu names the only channel so far, a Feishu group robot.
const HubAlertChannelFeishu = "feishu"

// HubAlertChannel is where problems are reported. Whoever knows the webhook
// can write to the group, so it is encrypted like the signing secret.
type HubAlertChannel struct {
	HubModel
	Channel          string     `json:"-" gorm:"size:32;not null;uniqueIndex;comment:渠道"`
	Enabled          bool       `json:"-" gorm:"not null;default:false;comment:是否开启"`
	WebhookEncrypted string     `json:"-" gorm:"type:text;comment:机器人地址密文"`
	SecretEncrypted  string     `json:"-" gorm:"type:text;comment:签名密钥密文"`
	PageURL          string     `json:"-" gorm:"column:page_url;size:500;comment:消息中的后台链接"`
	CheckedAt        *time.Time `json:"-" gorm:"comment:上次检查的分钟"`
	NextTryAt        *time.Time `json:"-" gorm:"comment:发送失败后的重发时间"`
	LastSentAt       *time.Time `json:"-" gorm:"comment:上次发送成功时间"`
	LastError        string     `json:"-" gorm:"size:500;comment:发送失败原因"`
	LastErrorAt      *time.Time `json:"-" gorm:"comment:上次发送失败时间"`
	UpdatedBy        uint       `json:"-" gorm:"comment:最后修改人"`
}

func (HubAlertChannel) TableName() string { return "hub_alert_channels" }

// HubAlertState remembers one problem until it is over, so that it is not
// reported every minute.
type HubAlertState struct {
	HubModel
	AlertKey    string     `gorm:"size:128;not null;uniqueIndex;comment:问题"`
	FirstSeenAt time.Time  `gorm:"not null;comment:首次出现时间"`
	AbsentSince *time.Time `gorm:"comment:从何时起没有再出现"`
	LastSentAt  *time.Time `gorm:"comment:上次提醒时间"`
}

func (HubAlertState) TableName() string { return "hub_alert_states" }
