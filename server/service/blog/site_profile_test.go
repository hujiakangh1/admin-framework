package blog_test

import (
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	example "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestSiteProfileServiceCreatesExactlyOneProfile(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	first, err := service.GetAdmin()
	require.NoError(t, err)
	second, err := service.GetAdmin()
	require.NoError(t, err)
	require.Equal(t, uint(1), first.ID)
	require.Equal(t, first.ID, second.ID)

	var count int64
	require.NoError(t, db.Model(&blog.SiteProfile{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestSiteProfileServicePublicOutputFiltersUnapprovedChannels(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	_, err := service.Save(blogReq.SaveSiteProfileReq{
		BrandName: "ERP Engineer",
		ContactChannels: []blog.ContactChannel{
			{Kind: "email", Label: "咨询邮箱", Value: "public@example.test", IsPublic: true},
			{Kind: "externalLink", Label: "Private", Value: "https://private.example.test", IsPublic: false},
		},
	})
	require.NoError(t, err)

	public, err := service.GetPublic()
	require.NoError(t, err)
	require.Len(t, public.ContactChannels, 1)
	require.Equal(t, "public@example.test", public.ContactChannels[0].Value)
}

func TestSiteProfileServiceRejectsUnsupportedPublicContact(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	for _, channels := range [][]blog.ContactChannel{
		{{Kind: "phone", Label: "电话", Value: "123", IsPublic: true}},
		{{Kind: "email", Label: "邮箱", Value: "   ", IsPublic: true}},
		{{Kind: "externalLink", Label: "HTTP", Value: "http://example.test", IsPublic: true}},
		{{Kind: "qrCode", Label: "QR", Value: "data:image/png;base64,abc", IsPublic: true}},
	} {
		_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: channels})
		require.EqualError(t, err, "联系渠道类型或内容无效")
	}
}

func TestSiteProfileServiceGetPublicDoesNotCreateMissingSingleton(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	_, err := service.GetPublic()
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var count int64
	require.NoError(t, db.Unscoped().Model(&blog.SiteProfile{}).Count(&count).Error)
	require.Equal(t, int64(0), count)
}

func TestSiteProfileServiceGetPublicDoesNotRestoreSoftDeletedSingleton(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)
	profile, err := service.Save(blogReq.SaveSiteProfileReq{BrandName: "Deleted profile"})
	require.NoError(t, err)
	require.NoError(t, db.Delete(&blog.SiteProfile{}, profile.ID).Error)

	_, err = service.GetPublic()
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var deleted blog.SiteProfile
	require.NoError(t, db.Unscoped().First(&deleted, profile.ID).Error)
	require.True(t, deleted.DeletedAt.Valid)

	var count int64
	require.NoError(t, db.Unscoped().Model(&blog.SiteProfile{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestSiteProfileServicePublicOutputHasNonNilCapabilities(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)
	_, err := service.Save(blogReq.SaveSiteProfileReq{})
	require.NoError(t, err)

	public, err := service.GetPublic()
	require.NoError(t, err)
	require.NotNil(t, public.Capabilities)
}

func TestSiteProfileServiceRejectsDuplicateAndExcessiveContacts(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: "email", Label: "邮箱一", Value: "public@example.test"},
		{Kind: "email", Label: "邮箱二", Value: "public@example.test"},
	}})
	require.EqualError(t, err, "联系渠道类型或内容无效")

	channels := make([]blog.ContactChannel, 11)
	for i := range channels {
		channels[i] = blog.ContactChannel{Kind: "email", Label: "邮箱", Value: "public@example.test"}
	}
	_, err = service.Save(blogReq.SaveSiteProfileReq{ContactChannels: channels})
	require.EqualError(t, err, "联系渠道类型或内容无效")
}

func TestSiteProfileServiceRejectsUncontrolledQRCodeAndNormalizesContact(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	service := blogService.NewSiteProfileService(db)

	_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: "qrCode", Label: "QR", Value: "https://external.example.test/qr.png"},
	}})
	require.EqualError(t, err, "联系渠道类型或内容无效")

	admin, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: " email ", Label: " 邮箱 ", Value: " public@example.test ", IsPublic: true},
	}})
	require.NoError(t, err)
	require.Equal(t, blog.ContactChannel{Kind: "email", Label: "邮箱", Value: "public@example.test", IsPublic: true}, admin.ContactChannels[0])
}

func TestSiteProfileServiceReturnsQRCodeLookupDatabaseError(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)
	_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: "qrCode", Label: "QR", Value: "https://example.test/qr.png"},
	}})
	require.Error(t, err)
	require.NotEqual(t, "联系渠道类型或内容无效", err.Error())
}

func TestSiteProfileServiceAcceptsOnlyTrustedPickerManagedQRCode(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	service := blogService.NewSiteProfileService(db)

	trustedLocalURL := "uploads/file/qr.png"
	trustedCloudURL := "https://bucket.example.test/qr.png"
	untrustedURL := "https://external.example.test/qr.png"
	for _, media := range []example.ExaFileUploadAndDownload{
		{Name: "local.png", Url: trustedLocalURL, Key: "local-key", IsServerUploaded: true},
		{Name: "cloud.png", Url: trustedCloudURL, Key: "cloud-key", IsServerUploaded: true},
		{Name: "imported.png", Url: untrustedURL, Key: "imported-key", IsServerUploaded: false},
	} {
		require.NoError(t, db.Create(&media).Error)
	}

	for _, value := range []string{"data:image/png;base64,abc", untrustedURL, "https://not-found.example.test/qr.png"} {
		_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{{Kind: "qrCode", Label: "QR", Value: value}}})
		require.EqualError(t, err, "联系渠道类型或内容无效")
	}
	for _, value := range []string{trustedLocalURL, trustedCloudURL} {
		admin, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{{Kind: "qrCode", Label: "QR", Value: value, IsPublic: true}}})
		require.NoError(t, err)
		require.Equal(t, value, admin.ContactChannels[0].Value)
	}
}

func TestSiteProfileServiceRejectsSoftDeletedTrustedQRCode(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	media := example.ExaFileUploadAndDownload{
		Name:             "deleted.png",
		Url:              "https://bucket.example.test/deleted.png",
		Key:              "deleted-key",
		IsServerUploaded: true,
	}
	require.NoError(t, db.Create(&media).Error)
	require.NoError(t, db.Delete(&media).Error)

	_, err := blogService.NewSiteProfileService(db).Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{{
		Kind: "qrCode", Label: "QR", Value: media.Url,
	}}})
	require.EqualError(t, err, "联系渠道类型或内容无效")
}

func TestSiteProfileServiceRecoversSoftDeletedSingletonWithoutLosingData(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)
	profile, err := service.Save(blogReq.SaveSiteProfileReq{BrandName: "Retained profile"})
	require.NoError(t, err)

	require.NoError(t, db.Delete(&blog.SiteProfile{}, profile.ID).Error)
	recovered, err := service.GetAdmin()
	require.NoError(t, err)
	require.Equal(t, uint(1), recovered.ID)
	require.Equal(t, "Retained profile", recovered.BrandName)

	var physicalCount int64
	require.NoError(t, db.Unscoped().Model(&blog.SiteProfile{}).Count(&physicalCount).Error)
	require.Equal(t, int64(1), physicalCount)
}

func TestSiteProfileServiceConcurrentAccessKeepsSingleton(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

	const callers = 8
	errs := make(chan error, callers)
	var ready sync.WaitGroup
	ready.Add(callers)
	start := make(chan struct{})
	for range callers {
		go func() {
			ready.Done()
			<-start
			_, err := service.GetAdmin()
			errs <- err
		}()
	}
	ready.Wait()
	close(start)
	for range callers {
		require.NoError(t, <-errs)
	}

	var count int64
	require.NoError(t, db.Model(&blog.SiteProfile{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

// Set BLOG_TEST_MYSQL_DSN to a disposable MySQL database to exercise InnoDB
// REPEATABLE READ using two independent connections and isolated table names.
func TestSiteProfileServiceMySQLRepeatableReadInitialSave(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("BLOG_TEST_MYSQL_DSN is not set")
	}
	prefix := fmt.Sprintf("blog_profile_test_%d_", time.Now().UnixNano())
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: prefix}})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(2)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&blog.SiteProfile{}))
	defer db.Migrator().DropTable(&blog.SiteProfile{})

	service := blogService.NewSiteProfileService(db)
	tx := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	var count int64
	require.NoError(t, tx.Model(&blog.SiteProfile{}).Count(&count).Error)
	// The transaction's snapshot now predates a singleton created on another connection.
	_, err = service.Save(blogReq.SaveSiteProfileReq{BrandName: "other writer"})
	require.NoError(t, err)
	profile, err := service.EnsureSingleton(tx)
	require.NoError(t, err)
	require.Equal(t, uint(1), profile.ID)
	require.Equal(t, "other writer", profile.BrandName)
	profile.BrandName = "snapshot writer"
	require.NoError(t, tx.Save(profile).Error)
	require.NoError(t, tx.Commit().Error)
	admin, err := service.GetAdmin()
	require.NoError(t, err)
	require.Equal(t, "snapshot writer", admin.BrandName)
}
