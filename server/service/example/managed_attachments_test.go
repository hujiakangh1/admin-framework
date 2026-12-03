package example

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	fileModel "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/stretchr/testify/require"
)

func setupManagedFiles(t *testing.T) *FileUploadAndDownloadService {
	t.Helper()
	db := openFileUploadAndDownloadSQLite(t)
	require.NoError(t, db.AutoMigrate(&fileModel.ExaAttachmentReference{}))
	oldDB, oldConfig := global.GVA_DB, global.GVA_CONFIG
	global.GVA_DB = db
	global.GVA_CONFIG.System.OssType = "local"
	root := t.TempDir()
	global.GVA_CONFIG.Local.StorePath = filepath.Join(root, "public")
	global.GVA_CONFIG.Local.PrivatePath = filepath.Join(root, "private")
	global.GVA_CONFIG.Local.Path = "uploads/file"
	t.Cleanup(func() { global.GVA_DB, global.GVA_CONFIG = oldDB, oldConfig })
	return &FileUploadAndDownloadService{}
}

func managedPNG(t *testing.T) []byte {
	t.Helper()
	var content bytes.Buffer
	require.NoError(t, png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 8, 8))))
	return content.Bytes()
}

func TestManagedUploadRegistersTemporaryAndControlsDownload(t *testing.T) {
	service := setupManagedFiles(t)
	file, err := service.UploadManagedFile(newTestFileHeader(t, "test.png", managedPNG(t)), UploadOptions{OwnerID: 12, Scene: "image", Visibility: "private", Temporary: true})
	require.NoError(t, err)
	require.NotZero(t, file.ID)
	require.Equal(t, file.ID, file.FileID)
	require.Equal(t, "temporary", file.Status)
	require.Equal(t, "local", file.Storage)
	require.Equal(t, uint(12), file.OwnerID)
	require.Equal(t, "image/png", file.Mime)
	_, _, err = service.DownloadFile(file.ID, 13, false)
	require.ErrorIs(t, err, ErrFileAccessDenied)
	diskPath, stored, err := service.DownloadFile(file.ID, 12, false)
	require.NoError(t, err)
	require.Equal(t, file.ID, stored.ID)
	actual, err := os.ReadFile(diskPath)
	require.NoError(t, err)
	require.Equal(t, managedPNG(t), actual)
	require.NoError(t, service.CommitFiles([]uint{file.ID}, 12))
	stored = fileModel.ExaFileUploadAndDownload{}
	require.NoError(t, global.GVA_DB.First(&stored, file.ID).Error)
	require.Equal(t, "active", stored.Status)
	require.Nil(t, stored.ExpiresAt)
}

func TestManagedExpiryPreservesReferencedAndLegacyFiles(t *testing.T) {
	service := setupManagedFiles(t)
	makeFile := func(name string) fileModel.ExaFileUploadAndDownload {
		file, err := service.UploadManagedFile(newTestFileHeader(t, name, managedPNG(t)), UploadOptions{OwnerID: 1, Scene: "image", Visibility: "public", Temporary: true})
		require.NoError(t, err)
		return file
	}
	abandoned, bound := makeFile("abandoned.png"), makeFile("bound.png")
	expiry := time.Now().Add(-time.Hour)
	require.NoError(t, ReplaceAttachmentReferences(global.GVA_DB, "test", 1, []uint{bound.ID}, 1))
	require.NoError(t, global.GVA_DB.Model(&fileModel.ExaFileUploadAndDownload{}).Where("id IN ?", []uint{abandoned.ID, bound.ID}).Updates(map[string]any{"status": "temporary", "expires_at": expiry}).Error)
	legacy := fileModel.ExaFileUploadAndDownload{Name: "legacy", Url: "uploads/file/legacy.png"}
	require.NoError(t, global.GVA_DB.Create(&legacy).Error)
	require.NoError(t, service.CleanupExpiredFiles(time.Now()))
	_, err := service.FindFile(abandoned.ID)
	require.Error(t, err)
	_, err = service.FindFile(bound.ID)
	require.NoError(t, err)
	_, err = service.FindFile(legacy.ID)
	require.NoError(t, err)
	require.ErrorIs(t, service.DeleteFileForUser(bound.ID, 1), ErrFileInUse)
	require.ErrorIs(t, service.ReleaseFiles([]uint{bound.ID}, 2), ErrFileAccessDenied)
}

func TestManagedDeletionProtectsBlogAndUsesStoredBackend(t *testing.T) {
	service := setupManagedFiles(t)
	file, err := service.UploadManagedFile(newTestFileHeader(t, "cover.png", managedPNG(t)), UploadOptions{OwnerID: 9, Scene: "image", Visibility: "public"})
	require.NoError(t, err)
	require.NoError(t, global.GVA_DB.AutoMigrate(&blogModel.Article{}))
	article := blogModel.Article{Slug: "attachment-test", CoverImageURL: file.Url}
	require.NoError(t, global.GVA_DB.Create(&article).Error)
	require.ErrorIs(t, service.DeleteFileForUser(file.ID, 9), ErrFileInUse)
	require.NoError(t, global.GVA_DB.Model(&article).Updates(map[string]any{"cover_image_url": "", "content_markdown": "![preview](" + file.ThumbnailURL + ")"}).Error)
	require.ErrorIs(t, service.DeleteFileForUser(file.ID, 9), ErrFileInUse)
	ids, err := ManagedFilesInText(global.GVA_DB, "<img src=\"/api/"+file.ThumbnailURL+"\">")
	require.NoError(t, err)
	require.Equal(t, []uint{file.ID}, ids)
	require.NoError(t, global.GVA_DB.Delete(&article).Error)
	global.GVA_CONFIG.System.OssType = "backend-changed-after-upload"
	require.NoError(t, service.DeleteFileForUser(file.ID, 9))
}

func TestManagedCleanupRechecksRetentionBeforeDeletion(t *testing.T) {
	service := setupManagedFiles(t)
	file, err := service.UploadManagedFile(newTestFileHeader(t, "keep.png", managedPNG(t)), UploadOptions{OwnerID: 9, Scene: "image", Visibility: "public", Temporary: true})
	require.NoError(t, err)
	require.NoError(t, service.CommitFiles([]uint{file.ID}, 9))
	now := time.Now().Add(48 * time.Hour)
	// A cleanup worker may have selected this row before a business save retained it.
	require.NoError(t, service.deleteManagedFileAt(file.ID, 0, false, false, &now))
	_, err = service.FindFile(file.ID)
	require.NoError(t, err)
}

func TestPrivateAttachmentReferenceDoesNotMatchAnotherFileIDPrefix(t *testing.T) {
	service := setupManagedFiles(t)
	file, err := service.UploadManagedFile(newTestFileHeader(t, "private.png", managedPNG(t)), UploadOptions{OwnerID: 9, Scene: "image", Visibility: "private"})
	require.NoError(t, err)
	require.NoError(t, global.GVA_DB.Exec("CREATE TABLE gva_announcements_info (id INTEGER PRIMARY KEY, deleted_at DATETIME, attachments TEXT, content TEXT)").Error)
	// /download/1 is not a reference to /download/10. New private files use
	// exact file-ID reference rows; historical URL scanning is for public media.
	require.NoError(t, global.GVA_DB.Exec("INSERT INTO gva_announcements_info (attachments, content) VALUES (?, ?)", file.Url+"0", "").Error)
	require.NoError(t, service.DeleteFileForUser(file.ID, 9))
}

func TestManagedDeletionProtectsCertificationImages(t *testing.T) {
	service := setupManagedFiles(t)
	file, err := service.UploadManagedFile(newTestFileHeader(t, "certificate.png", managedPNG(t)), UploadOptions{OwnerID: 9, Scene: "image", Visibility: "public"})
	require.NoError(t, err)
	require.NoError(t, global.GVA_DB.AutoMigrate(&blogModel.SiteProfile{}))
	profile := blogModel.SiteProfile{CertificationsJSON: blogModel.LongText(`[{"imageUrl":"` + file.Url + `"}]`)}
	require.NoError(t, global.GVA_DB.Create(&profile).Error)
	require.ErrorIs(t, service.DeleteFileForUser(file.ID, 9), ErrFileInUse)
}

func TestManagedUploadCompensatesFailedRegistration(t *testing.T) {
	service := setupManagedFiles(t)
	require.NoError(t, global.GVA_DB.Migrator().DropTable(&fileModel.ExaFileUploadAndDownload{}))
	_, err := service.UploadManagedFile(newTestFileHeader(t, "test.png", managedPNG(t)), UploadOptions{OwnerID: 1, Scene: "image", Visibility: "public"})
	require.Error(t, err)
	var objects []string
	require.NoError(t, filepath.Walk(global.GVA_CONFIG.Local.StorePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			objects = append(objects, path)
		}
		return nil
	}))
	require.Empty(t, objects)
}

func TestAttachmentReferencesLetOtherEditorsKeepBoundPrivateFiles(t *testing.T) {
	service := setupManagedFiles(t)
	upload := func(name string) fileModel.ExaFileUploadAndDownload {
		file, err := service.UploadManagedFile(newTestFileHeader(t, name, managedPNG(t)), UploadOptions{OwnerID: 1, Scene: "attachment", Visibility: "private", Temporary: true})
		require.NoError(t, err)
		return file
	}
	bound, unbound := upload("bound.png"), upload("unbound.png")
	require.NoError(t, ReplaceAttachmentReferences(global.GVA_DB, "announcement", 7, []uint{bound.ID}, 1))
	// Another editor saving the record keeps the existing private attachment.
	require.NoError(t, ReplaceAttachmentReferences(global.GVA_DB, "announcement", 7, []uint{bound.ID}, 2))
	// But cannot attach someone else's private file that was never bound here.
	require.ErrorIs(t, ReplaceAttachmentReferences(global.GVA_DB, "announcement", 7, []uint{bound.ID, unbound.ID}, 2), ErrFileAccessDenied)
	require.ErrorIs(t, ReplaceAttachmentReferences(global.GVA_DB, "announcement", 8, []uint{bound.ID}, 2), ErrFileAccessDenied)
}
