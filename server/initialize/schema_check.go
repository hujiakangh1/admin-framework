package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"go.uber.org/zap"
)

// checkManagedFileSchema runs when auto-migrate is disabled. It does not change
// the database: it only reports, at startup, attachment columns that a skipped
// migration left out, instead of letting uploads fail later with a vague error.
// It returns the missing items so callers and tests can act on them.
func checkManagedFileSchema() []string {
	if global.GVA_DB == nil {
		return nil
	}
	missing, err := example.MissingManagedFileSchema(global.GVA_DB)
	if err != nil {
		global.GVA_LOG.Warn("attachment schema check failed", zap.Error(err))
		return nil
	}
	if len(missing) > 0 {
		global.GVA_LOG.Error("attachment schema is out of date: run the controlled database migration (see docs/operations/local-attachments.md); uploads and the file list will fail until then",
			zap.Strings("missing", missing))
	}
	return missing
}
