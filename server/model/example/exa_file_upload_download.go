package example

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"gorm.io/gorm"
	"time"
)

type ExaFileUploadAndDownload struct {
	global.GVA_MODEL
	Name             string     `json:"name" form:"name" gorm:"column:name;comment:文件名"`                                       // 文件名
	ClassId          int        `json:"classId" form:"classId" gorm:"default:0;type:int;column:class_id;comment:分类id;"`        // 分类id
	Url              string     `json:"url" form:"url" gorm:"column:url;comment:文件地址"`                                         // 文件地址
	Tag              string     `json:"tag" form:"tag" gorm:"column:tag;comment:文件标签"`                                         // 文件标签
	Key              string     `json:"key" form:"key" gorm:"column:key;comment:编号"`                                           // 编号
	IsServerUploaded bool       `json:"-" form:"-" gorm:"column:is_server_uploaded;not null;default:false;comment:是否由服务器成功上传"` // 是否由服务器成功上传
	FileID           uint       `json:"fileId" gorm:"-"`
	Size             int64      `json:"size" gorm:"not null;default:0"`
	Mime             string     `json:"mime" gorm:"size:150"`
	Width            int        `json:"width" gorm:"not null;default:0"`
	Height           int        `json:"height" gorm:"not null;default:0"`
	OwnerID          uint       `json:"ownerId" gorm:"index;not null;default:0"`
	Storage          string     `json:"storage" gorm:"size:32"`
	Scene            string     `json:"scene" gorm:"size:32"`
	Visibility       string     `json:"visibility" gorm:"size:16;not null;default:public"`
	Status           string     `json:"status" gorm:"size:16;index;not null;default:active"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty" gorm:"index"`
	ThumbnailKey     string     `json:"-"`
	ThumbnailURL     string     `json:"thumbnailUrl"`
}

func (file *ExaFileUploadAndDownload) AfterFind(*gorm.DB) error {
	file.FileID = file.ID
	return nil
}

func (file *ExaFileUploadAndDownload) AfterCreate(*gorm.DB) error {
	file.FileID = file.ID
	return nil
}

func (ExaFileUploadAndDownload) TableName() string {
	return "exa_file_upload_and_downloads"
}
