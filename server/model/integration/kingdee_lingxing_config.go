package integration

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type KingdeeLingxingConfig struct {
	global.GVA_MODEL
	Name               string `json:"name" form:"name" gorm:"size:100;not null;comment:配置名称"`
	SystemType         string `json:"systemType" form:"systemType" gorm:"size:32;not null;index:idx_kdlx_config_default,priority:1;comment:系统类型 kingdee/lingxing"`
	BaseURL            string `json:"baseUrl" form:"baseUrl" gorm:"size:255;not null;comment:接口地址"`
	TenantID           string `json:"tenantId" form:"tenantId" gorm:"size:100;comment:租户标识"`
	AccountID          string `json:"accountId" form:"accountId" gorm:"size:100;comment:账套或店铺标识"`
	AppKey             string `json:"appKey" form:"appKey" gorm:"size:255;comment:应用Key"`
	AppSecretEncrypted string `json:"-" gorm:"column:app_secret_encrypted;size:1024;comment:加密应用密钥"`
	UsernameEncrypted  string `json:"-" gorm:"size:1024;comment:加密用户名"`
	PasswordEncrypted  string `json:"-" gorm:"size:1024;comment:加密密码"`
	ExtraConfigJSON    string `json:"extraConfigJson" form:"extraConfigJson" gorm:"type:text;comment:扩展配置JSON"`
	IsActive           bool   `json:"isActive" form:"isActive" gorm:"comment:是否启用"`
	IsDefault          bool   `json:"isDefault" form:"isDefault" gorm:"index:idx_kdlx_config_default,priority:2;comment:是否默认配置"`
	Remark             string `json:"remark" form:"remark" gorm:"size:500;comment:备注"`
}

func (KingdeeLingxingConfig) TableName() string {
	return "kdlx_configs"
}
