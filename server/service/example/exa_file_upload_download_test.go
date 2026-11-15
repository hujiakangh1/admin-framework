package example

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	fileModel "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// Set BLOG_TEST_MYSQL_DSN to a disposable MySQL database to run this integration
// test. It exercises the persisted migration default and never calls cloud OSS.
func TestFileUploadAndDownloadServiceMySQLProvenance(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("BLOG_TEST_MYSQL_DSN is not set")
	}

	prefix := fmt.Sprintf("file_upload_test_%d_", time.Now().UnixNano())
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&fileModel.ExaFileUploadAndDownload{}))
	defer db.Migrator().DropTable(&fileModel.ExaFileUploadAndDownload{})

	previousDB := global.GVA_DB
	oldSystem := global.GVA_CONFIG.System
	oldLocal := global.GVA_CONFIG.Local
	global.GVA_DB = db
	t.Cleanup(func() {
		global.GVA_DB = previousDB
		global.GVA_CONFIG.System = oldSystem
		global.GVA_CONFIG.Local = oldLocal
	})

	assertFileUploadMigrationDefaultIsUntrusted(t, db)
	assertImportURLForcesUntrusted(t, db)
	assertUploadFilePersistsTrustedLocalMedia(t, db)
	assertExactUploadPairDoesNotTrustKeyCollision(t, db)
}

func TestFileUploadAndDownloadServiceDeleteFileProvenance(t *testing.T) {
	db := openFileUploadAndDownloadSQLite(t)
	previousDB := global.GVA_DB
	oldSystem := global.GVA_CONFIG.System
	oldLocal := global.GVA_CONFIG.Local
	global.GVA_DB = db
	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = t.TempDir()
	t.Cleanup(func() {
		global.GVA_DB = previousDB
		global.GVA_CONFIG.System = oldSystem
		global.GVA_CONFIG.Local = oldLocal
	})

	t.Run("removes imported record without deleting arbitrary local object", func(t *testing.T) {
		key := "managed-object-that-import-does-not-own"
		objectPath := filepath.Join(global.GVA_CONFIG.Local.StorePath, key)
		require.NoError(t, os.WriteFile(objectPath, []byte("must remain"), 0o600))

		imported := fileModel.ExaFileUploadAndDownload{
			Name:             "external.png",
			Url:              "https://external.example.test/external.png",
			Key:              key,
			IsServerUploaded: false,
		}
		require.NoError(t, db.Create(&imported).Error)

		require.NoError(t, (&FileUploadAndDownloadService{}).DeleteFile(fileModel.ExaFileUploadAndDownload{
			GVA_MODEL: global.GVA_MODEL{ID: imported.ID},
		}))
		_, err := os.Stat(objectPath)
		require.NoError(t, err)
		assertFileUploadAndDownloadDeleted(t, db, imported.ID)
	})

	t.Run("deletes trusted object and authoritative database record", func(t *testing.T) {
		key := "trusted-managed-object"
		objectPath := filepath.Join(global.GVA_CONFIG.Local.StorePath, key)
		require.NoError(t, os.WriteFile(objectPath, []byte("must delete"), 0o600))

		trusted := fileModel.ExaFileUploadAndDownload{
			Name:             "trusted.png",
			Url:              "uploads/trusted.png",
			Key:              key,
			IsServerUploaded: true,
		}
		require.NoError(t, db.Create(&trusted).Error)

		callerSuppliedFile := fileModel.ExaFileUploadAndDownload{
			GVA_MODEL: global.GVA_MODEL{ID: trusted.ID},
			Key:       "attacker-controlled-key",
		}
		require.NoError(t, (&FileUploadAndDownloadService{}).DeleteFile(callerSuppliedFile))
		_, err := os.Stat(objectPath)
		require.ErrorIs(t, err, os.ErrNotExist)
		assertFileUploadAndDownloadDeleted(t, db, trusted.ID)
	})
}

func openFileUploadAndDownloadSQLite(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file:"+filepath.Join(t.TempDir(), "files.db")+"?cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&fileModel.ExaFileUploadAndDownload{}))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func assertFileUploadAndDownloadDeleted(t *testing.T, db *gorm.DB, id uint) {
	t.Helper()

	var count int64
	require.NoError(t, db.Unscoped().Model(&fileModel.ExaFileUploadAndDownload{}).Where("id = ?", id).Count(&count).Error)
	require.Zero(t, count)
}

func assertFileUploadMigrationDefaultIsUntrusted(t *testing.T, db *gorm.DB) {
	t.Helper()

	statement := &gorm.Statement{DB: db}
	require.NoError(t, statement.Parse(&fileModel.ExaFileUploadAndDownload{}))
	require.NoError(t, db.Exec(
		"INSERT INTO "+statement.Table+" (name, url, `key`) VALUES (?, ?, ?)",
		"legacy.png", "https://legacy.example.test/file.png", "legacy-key",
	).Error)

	var stored fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("`key` = ?", "legacy-key").First(&stored).Error)
	require.False(t, stored.IsServerUploaded)
}

func assertImportURLForcesUntrusted(t *testing.T, db *gorm.DB) {
	t.Helper()

	service := FileUploadAndDownloadService{}
	files := []fileModel.ExaFileUploadAndDownload{{
		Name:             "forged.png",
		Url:              "https://import.example.test/forged.png",
		Key:              "forged-key",
		IsServerUploaded: true,
	}}
	require.NoError(t, service.ImportURL(&files))
	require.False(t, files[0].IsServerUploaded)

	var stored fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("url = ?", "https://import.example.test/forged.png").First(&stored).Error)
	require.False(t, stored.IsServerUploaded)
	require.Empty(t, stored.Key)
}

func assertUploadFilePersistsTrustedLocalMedia(t *testing.T, db *gorm.DB) {
	t.Helper()

	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = t.TempDir()
	global.GVA_CONFIG.Local.Path = "uploads/test"

	service := FileUploadAndDownloadService{}
	stored, err := service.UploadFile(newTestFileHeader(t, "qr.png", managedPNG(t)), "0", 7)
	require.NoError(t, err)
	require.True(t, stored.IsServerUploaded)

	var persisted fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("`key` = ? AND url = ?", stored.Key, stored.Url).First(&persisted).Error)
	require.True(t, persisted.IsServerUploaded)

	unsaved, err := service.UploadFile(newTestFileHeader(t, "preview.png", managedPNG(t)), "1", 7)
	require.NoError(t, err)
	require.True(t, unsaved.IsServerUploaded)
	var count int64
	require.NoError(t, db.Where("`key` = ? AND url = ?", unsaved.Key, unsaved.Url).Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.Equal(t, "temporary", unsaved.Status)
}

func assertExactUploadPairDoesNotTrustKeyCollision(t *testing.T, db *gorm.DB) {
	t.Helper()

	service := FileUploadAndDownloadService{}
	imported := fileModel.ExaFileUploadAndDownload{
		Name:             "imported.png",
		Url:              "https://import.example.test/arbitrary.png",
		Key:              "colliding-key",
		IsServerUploaded: false,
	}
	require.NoError(t, db.Create(&imported).Error)

	require.NoError(t, service.persistServerUploadedFile(fileModel.ExaFileUploadAndDownload{
		Name: "uploaded.png",
		Url:  "https://bucket.example.test/successful.png",
		Key:  "colliding-key",
	}))

	var arbitrary fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("url = ?", imported.Url).First(&arbitrary).Error)
	require.False(t, arbitrary.IsServerUploaded)

	var successful fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("url = ?", "https://bucket.example.test/successful.png").First(&successful).Error)
	require.True(t, successful.IsServerUploaded)
}

func newTestFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	request := httptest.NewRequest("POST", "/upload", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	require.NoError(t, request.ParseMultipartForm(int64(body.Len())))
	return request.MultipartForm.File["file"][0]
}
