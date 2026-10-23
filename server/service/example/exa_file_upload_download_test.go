package example

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	fileModel "github.com/flipped-aurora/gin-vue-admin/server/model/example"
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
	require.NoError(t, db.Where("`key` = ?", "forged-key").First(&stored).Error)
	require.False(t, stored.IsServerUploaded)
}

func assertUploadFilePersistsTrustedLocalMedia(t *testing.T, db *gorm.DB) {
	t.Helper()

	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = t.TempDir()
	global.GVA_CONFIG.Local.Path = "uploads/test"

	service := FileUploadAndDownloadService{}
	stored, err := service.UploadFile(newTestFileHeader(t, "qr.png", []byte("qr")), "0", 7)
	require.NoError(t, err)
	require.True(t, stored.IsServerUploaded)

	var persisted fileModel.ExaFileUploadAndDownload
	require.NoError(t, db.Where("`key` = ? AND url = ?", stored.Key, stored.Url).First(&persisted).Error)
	require.True(t, persisted.IsServerUploaded)

	unsaved, err := service.UploadFile(newTestFileHeader(t, "preview.png", []byte("preview")), "1", 7)
	require.NoError(t, err)
	require.True(t, unsaved.IsServerUploaded)
	var count int64
	require.NoError(t, db.Where("`key` = ? AND url = ?", unsaved.Key, unsaved.Url).Count(&count).Error)
	require.Zero(t, count)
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
