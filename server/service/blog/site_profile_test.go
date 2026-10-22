package blog_test

import (
	"sync"
	"testing"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	example "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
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

func TestSiteProfileServicePublicOutputHasNonNilCapabilities(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewSiteProfileService(db)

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

func TestSiteProfileServiceAcceptsOnlyPickerManagedQRCode(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	require.NoError(t, db.Create(&example.ExaFileUploadAndDownload{
		Name: "contact-qr.png",
		Url:  "https://oss.example.test/blog/contact-qr.png",
	}).Error)
	service := blogService.NewSiteProfileService(db)

	_, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: "qrCode", Label: "QR", Value: "/uploads/file/fabricated.png", IsPublic: true},
	}})
	require.EqualError(t, err, "联系渠道类型或内容无效")

	admin, err := service.Save(blogReq.SaveSiteProfileReq{ContactChannels: []blog.ContactChannel{
		{Kind: "qrCode", Label: "QR", Value: "https://oss.example.test/blog/contact-qr.png", IsPublic: true},
	}})
	require.NoError(t, err)
	require.Equal(t, "https://oss.example.test/blog/contact-qr.png", admin.ContactChannels[0].Value)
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
