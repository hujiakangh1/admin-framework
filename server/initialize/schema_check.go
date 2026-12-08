package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// checkManagedFileSchema runs when auto-migrate is disabled. It does not change
// the database: it only reports, at startup, attachment columns that a skipped
// migration left out, instead of letting uploads fail later with a vague error.
// It returns the missing items so callers and tests can act on them.
func checkManagedFileSchema() []string {
	return reportMissingSchema(example.MissingManagedFileSchema,
		"attachment schema check failed",
		"attachment schema is out of date: run the controlled database migration (see docs/operations/local-attachments.md); uploads and the file list will fail until then")
}

// checkBlogSchema does the same for the blog tables, so a column added by a new
// release (such as blog_site_profiles.certifications_json) is reported at
// startup instead of surfacing later as a failed save.
func checkBlogSchema() []string {
	return reportMissingSchema(blog.MissingBlogSchema,
		"blog schema check failed",
		"blog schema is out of date: run the controlled database migration (see docs/operations/local-attachments.md); blog saves will fail until then")
}

func reportMissingSchema(check func(*gorm.DB) ([]string, error), failedMessage, outdatedMessage string) []string {
	if global.GVA_DB == nil {
		return nil
	}
	missing, err := check(global.GVA_DB)
	if err != nil {
		global.GVA_LOG.Warn(failedMessage, zap.Error(err))
		return nil
	}
	if len(missing) > 0 {
		global.GVA_LOG.Error(outdatedMessage, zap.Strings("missing", missing))
	}
	return missing
}
