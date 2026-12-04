package initialize

import (
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestStartupSchemaCheckReportsMissingAttachmentColumns(t *testing.T) {
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = previousDB, previousLog })
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy.db")), &gorm.Config{})
	require.NoError(t, err)
	// Close before t.TempDir cleanup: Windows cannot delete an open SQLite file.
	t.Cleanup(func() {
		raw, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, raw.Close())
	})
	require.NoError(t, db.Exec("CREATE TABLE exa_file_upload_and_downloads (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at DATETIME, updated_at DATETIME, deleted_at DATETIME, name TEXT, class_id INTEGER DEFAULT 0, url TEXT, tag TEXT, `key` TEXT)").Error)
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	require.Contains(t, checkManagedFileSchema(), "exa_file_upload_and_downloads.status")

	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}, &example.ExaAttachmentReference{}))
	require.Empty(t, checkManagedFileSchema())
}
