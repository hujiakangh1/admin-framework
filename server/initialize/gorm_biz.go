package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

func bizModel() error {
	db := global.GVA_DB
	err := db.AutoMigrate(bizModels()...)
	if err != nil {
		return err
	}
	return nil
}

// bizModels lists the business tables migrated by bizModel.
func bizModels() []interface{} {
	return []interface{}{
		example.ExaFile{},

		example.ExaFileChunk{},

		example.ExaAttachmentCategory{},
		integration.KingdeeLingxingConfig{},
		integration.KingdeeLingxingMapping{},
		integration.KingdeeLingxingCursor{},
		integration.KingdeeLingxingRecord{},
		integration.KingdeeLingxingRunLog{},
		integration.KingdeeLingxingSchedule{},
		integration.HubFlow{},
		integration.HubTask{},
		integration.HubTaskLog{},
		integration.HubDocLink{},
		integration.HubAPIUsage{},
		integration.HubSourceItem{},
		integration.HubApprovalForm{},
		integration.HubApprovalItem{},
		integration.HubAlertChannel{},
		integration.HubAlertState{},
		integration.HubReconcileSetting{},
		integration.HubReconcileCheck{},
		integration.HubReconcileItem{},
		blog.Article{},
		blog.CaseStudy{},
		blog.SiteProfile{},
		blog.SlugReservation{},
		blog.GitHubProject{},
		blog.VisitorLink{},
		blog.Visit{},
		blog.VisitPage{},
	}
}
