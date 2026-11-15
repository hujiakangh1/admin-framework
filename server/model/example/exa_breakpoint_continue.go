package example

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// file struct, 文件结构体
type ExaFile struct {
	global.GVA_MODEL
	OwnerID         uint       `json:"ownerId" gorm:"index;not null;default:0"`
	SessionID       string     `json:"sessionId" gorm:"size:32;index"`
	Scene           string     `json:"scene" gorm:"size:32"`
	FileID          uint       `json:"fileId" gorm:"index"`
	Completing      bool       `json:"-" gorm:"not null;default:false"`
	ProcessingToken string     `json:"-" gorm:"size:32"`
	ProcessingUntil *time.Time `json:"-" gorm:"index"`
	FileName        string
	FileMd5         string
	FilePath        string
	ExaFileChunk    []ExaFileChunk
	ChunkTotal      int
	IsFinish        bool
}

// file chunk struct, 切片结构体
type ExaFileChunk struct {
	global.GVA_MODEL
	ExaFileID       uint
	FileChunkNumber int
	FileChunkPath   string `json:"-"`
	Size            int64  `json:"size"`
	Md5             string `json:"md5" gorm:"size:32"`
}
