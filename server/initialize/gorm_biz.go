package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

func bizModel() error {
	db := global.GVA_DB
	err := db.AutoMigrate(
		blog.Article{}, blog.CaseStudy{}, blog.SiteProfile{}, blog.SlugReservation{},
		example.ExaFile{},

		example.ExaFileChunk{},

		example.ExaAttachmentCategory{},
		integration.KingdeeLingxingConfig{},
		integration.KingdeeLingxingMapping{},
		integration.KingdeeLingxingCursor{},
		integration.KingdeeLingxingRecord{},
		integration.KingdeeLingxingRunLog{},
	)
	if err != nil {
		return err
	}
	return nil
}
