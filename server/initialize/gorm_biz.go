package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
)

func bizModel() error {
	db := global.GVA_DB
	err := db.AutoMigrate(
		example.ExaFile{},

		example.ExaFileChunk{},

		example.ExaAttachmentCategory{},
	)
	if err != nil {
		return err
	}
	return nil
}
