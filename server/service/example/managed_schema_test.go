package example

import (
	"path/filepath"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	fileModel "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// legacyAttachmentTable is the table shape before managed attachments, as a
// production database with disable-auto-migrate still has it.
const legacyAttachmentTable = "CREATE TABLE exa_file_upload_and_downloads (id INTEGER PRIMARY KEY AUTOINCREMENT, created_at DATETIME, updated_at DATETIME, deleted_at DATETIME, name TEXT, class_id INTEGER DEFAULT 0, url TEXT, tag TEXT, `key` TEXT)"

func TestMissingManagedFileSchemaReportsSkippedMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "legacy.db")), &gorm.Config{})
	require.NoError(t, err)
	// Close before t.TempDir cleanup: Windows cannot delete an open SQLite file.
	t.Cleanup(func() {
		raw, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, raw.Close())
	})
	require.NoError(t, db.Exec(legacyAttachmentTable).Error)
	missing, err := MissingManagedFileSchema(db)
	require.NoError(t, err)
	require.Contains(t, missing, "exa_file_upload_and_downloads.is_server_uploaded")
	require.Contains(t, missing, "exa_file_upload_and_downloads.status")
	require.Contains(t, missing, "exa_attachment_references")
	require.NotContains(t, missing, "exa_file_upload_and_downloads.name")

	require.NoError(t, db.AutoMigrate(&fileModel.ExaFileUploadAndDownload{}, &fileModel.ExaAttachmentReference{}))
	missing, err = MissingManagedFileSchema(db)
	require.NoError(t, err)
	require.Empty(t, missing)
}

func TestManagedUploadOnLegacySchemaIsARegistryError(t *testing.T) {
	service := setupManagedFiles(t)
	require.NoError(t, global.GVA_DB.Migrator().DropTable(&fileModel.ExaFileUploadAndDownload{}))
	require.NoError(t, global.GVA_DB.Exec(legacyAttachmentTable).Error)
	_, err := service.UploadManagedFile(newTestFileHeader(t, "photo.png", managedPNG(t)), UploadOptions{OwnerID: 1, Scene: "image", Visibility: "public"})
	require.ErrorIs(t, err, ErrAttachmentRegistry)
	require.NotErrorIs(t, err, ErrAttachmentStorage)
}
