package blog_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
)

func article(slug string) req.SaveArticleReq {
	return req.SaveArticleReq{Title: "BOS 实践", Slug: slug, Summary: "技术摘要", ContentMarkdown: "## 实现\n正文", Featured: true}
}
func caseStudy(slug string) req.SaveCaseStudyReq {
	return req.SaveCaseStudyReq{Title: "集成案例", Slug: slug, Scenario: "制造", ResultSummary: "减少重复录入", PainPoints: "重复录入", Solution: "接口集成", ResultMetrics: "改善流程", TechnologyStack: []string{"Go", "BOS", "Go"}}
}

func TestValidateSlugAndGlobalReservation(t *testing.T) {
	db := newBlogTestDB(t)
	slug, err := svc.ValidateSlug("  bos-plugin-v2  ")
	require.NoError(t, err)
	require.Equal(t, "bos-plugin-v2", slug)
	for _, value := range []string{"", "a", "Bos-Plugin", "bos_plugin", "-bos", "bos-", strings.Repeat("a", 121)} {
		_, err := svc.ValidateSlug(value)
		require.Error(t, err, value)
	}
	require.NoError(t, svc.ReserveSlug(db, "bos-plugin", "article", 1))
	require.NoError(t, svc.ReserveSlug(db, "bos-plugin", "article", 1))
	require.EqualError(t, svc.ReserveSlug(db, "bos-plugin", "case", 1), "slug 已被文章或案例使用")
	var count int64
	require.NoError(t, db.Model(&model.SlugReservation{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestArticleServicePublicationVisibilityAndPermanentURLs(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewArticleService(db)
	input := article("bos-plugin")
	a, err := s.Save(input)
	require.NoError(t, err)
	require.Equal(t, "draft", a.Status)
	_, err = s.FindPublicBySlug(a.Slug)
	require.ErrorIs(t, err, svc.ErrPublicContentNotFound)
	at := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, s.Publish(a.ID, &at))
	public, err := s.FindPublicBySlug(a.Slug)
	require.NoError(t, err)
	require.Equal(t, "BOS 实践", public.Title)
	require.Equal(t, "技术摘要", public.SEODescription)
	encoded, err := json.Marshal(public)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(encoded, &fields))
	for _, name := range []string{"id", "status", "createdAt", "updatedAt", "deletedAt"} {
		require.NotContains(t, fields, name)
	}
	require.NoError(t, s.Offline(a.ID))
	_, err = s.FindPublicBySlug(a.Slug)
	require.ErrorIs(t, err, svc.ErrPublicContentNotFound)
	input.ID = a.ID
	input.Slug = "changed-slug"
	_, err = s.Save(input)
	require.EqualError(t, err, "已发布内容不能修改 slug")
	input.Slug = a.Slug
	_, err = s.Save(input)
	require.NoError(t, err)
	require.NoError(t, s.Publish(a.ID, nil))
	require.NoError(t, s.Delete(a.ID))
	_, err = s.FindPublicBySlug(a.Slug)
	require.ErrorIs(t, err, svc.ErrPublicContentNotFound)
	_, err = svc.NewCaseStudyService(db).Save(caseStudy(a.Slug))
	require.EqualError(t, err, "slug 已被文章或案例使用")
}

func TestArticleServiceValidationRollbackAndDraftRename(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewArticleService(db)
	input := article("old-draft")
	input.Summary = ""
	a, err := s.Save(input)
	require.NoError(t, err)
	require.EqualError(t, s.Publish(a.ID, nil), "发布文章缺少：摘要")
	input.ID = a.ID
	input.Slug = "new-draft"
	_, err = s.Save(input)
	require.NoError(t, err)
	_, err = svc.NewCaseStudyService(db).Save(caseStudy("old-draft"))
	require.NoError(t, err)
	input.ID = 0
	input.Slug = "old-draft"
	_, err = s.Save(input)
	require.Error(t, err)
	var count int64
	require.NoError(t, db.Model(&model.Article{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	input.Slug = "bad-cover"
	input.CoverImageURL = "javascript:alert(1)"
	_, err = s.Save(input)
	require.Error(t, err)
}

func TestArticleServiceListsOnlyPublishedAndClampsPagination(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewArticleService(db)
	for i := 0; i < 4; i++ {
		input := article(fmt.Sprintf("article-%d", i))
		input.Featured = i%2 == 0
		a, err := s.Save(input)
		require.NoError(t, err)
		if i < 3 {
			at := time.Date(2026, 10, 21, i, 0, 0, 0, time.UTC)
			require.NoError(t, s.Publish(a.ID, &at))
		}
	}
	page, err := s.ListPublic(req.PublicListReq{PageInfo: commonReq.PageInfo{Page: -1, PageSize: 200}})
	require.NoError(t, err)
	require.EqualValues(t, 3, page.Total)
	require.Equal(t, 1, page.Page)
	require.Equal(t, 100, page.PageSize)
	encoded, _ := json.Marshal(page.List)
	require.NotContains(t, string(encoded), "article-3")
	require.Less(t, strings.Index(string(encoded), "article-2"), strings.Index(string(encoded), "article-1"))
	yes := true
	page, err = s.ListPublic(req.PublicListReq{Featured: &yes})
	require.NoError(t, err)
	require.EqualValues(t, 2, page.Total)
	page, err = s.ListAdmin(req.AdminListReq{Status: "draft"})
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
}

func TestCaseServiceOrderValidationAndVisibility(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewCaseStudyService(db)
	for i, slug := range []string{"third-case", "second-case", "first-case"} {
		input := caseStudy(slug)
		input.SortOrder = 2 - i
		a, err := s.Save(input)
		require.NoError(t, err)
		require.Equal(t, []string{"Go", "BOS"}, a.TechnologyStack)
		require.NoError(t, s.Publish(a.ID, nil))
	}
	page, err := s.ListPublic(req.PublicListReq{})
	require.NoError(t, err)
	data, _ := json.Marshal(page.List)
	require.Less(t, strings.Index(string(data), "first-case"), strings.Index(string(data), "second-case"))
	a, err := s.Save(caseStudy("draft-case"))
	require.NoError(t, err)
	_, err = s.FindPublicBySlug(a.Slug)
	require.ErrorIs(t, err, svc.ErrPublicContentNotFound)
	require.NoError(t, s.Publish(a.ID, nil))
	input := caseStudy("new-case")
	input.ID = a.ID
	_, err = s.Save(input)
	require.EqualError(t, err, "已发布内容不能修改 slug")
	require.NoError(t, s.Offline(a.ID))
	_, err = s.FindPublicBySlug(a.Slug)
	require.ErrorIs(t, err, svc.ErrPublicContentNotFound)
	input = caseStudy("invalid-case")
	input.TechnologyStack = []string{" "}
	_, err = s.Save(input)
	require.Error(t, err)
	input = caseStudy("missing-results")
	input.ResultMetrics = ""
	a, err = s.Save(input)
	require.NoError(t, err)
	require.EqualError(t, s.Publish(a.ID, nil), "发布案例缺少：成果指标")
}

func TestSiteProfileServiceSingletonAndContactPrivacy(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewSiteProfileService(db)
	first, err := s.GetAdmin()
	require.NoError(t, err)
	second, err := s.GetAdmin()
	require.NoError(t, err)
	require.EqualValues(t, 1, first.ID)
	require.Equal(t, first.ID, second.ID)
	_, err = s.Save(req.SaveSiteProfileReq{BrandName: "ERP 工程师", ContactChannels: []model.ContactChannel{{Kind: "email", Label: "公开邮箱", Value: "public@example.test", IsPublic: true}, {Kind: "externalLink", Label: "内部资料", Value: "https://private.example.test", IsPublic: false}}})
	require.NoError(t, err)
	public, err := s.GetPublic()
	require.NoError(t, err)
	require.Len(t, public.ContactChannels, 1)
	require.Equal(t, "public@example.test", public.ContactChannels[0].Value)
	require.NotNil(t, public.Capabilities)
	var count int64
	require.NoError(t, db.Model(&model.SiteProfile{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	for _, channel := range []model.ContactChannel{{Kind: "phone", Label: "电话", Value: "123"}, {Kind: "email", Label: "邮箱", Value: "invalid"}, {Kind: "externalLink", Label: "链接", Value: "javascript:alert(1)"}, {Kind: "qrCode", Label: "二维码", Value: "data:image/png;base64,abc"}} {
		_, err = s.Save(req.SaveSiteProfileReq{ContactChannels: []model.ContactChannel{channel}})
		require.Error(t, err)
	}
}

func TestSiteProfileServiceCorruptJSONFailsClosed(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.Create(&model.SiteProfile{GVA_MODEL: global.GVA_MODEL{ID: 1}, ContactChannelsJSON: "broken", CapabilitiesJSON: "[]"}).Error)
	_, err := svc.NewSiteProfileService(db).GetPublic()
	require.Error(t, err)
}

func TestContentSaveReportsSameTypeSlugConflict(t *testing.T) {
	db := newBlogTestDB(t)
	_, err := svc.NewArticleService(db).Save(article("same-article"))
	require.NoError(t, err)
	_, err = svc.NewArticleService(db).Save(article("same-article"))
	require.EqualError(t, err, "slug 已被文章或案例使用")
	_, err = svc.NewCaseStudyService(db).Save(caseStudy("same-case"))
	require.NoError(t, err)
	_, err = svc.NewCaseStudyService(db).Save(caseStudy("same-case"))
	require.EqualError(t, err, "slug 已被文章或案例使用")
}

func TestPublishedSaveCannotClearRequiredArticleContent(t *testing.T) {
	db := newBlogTestDB(t)
	s := svc.NewArticleService(db)
	input := article("published-save-validation")
	a, err := s.Save(input)
	require.NoError(t, err)
	require.NoError(t, s.Publish(a.ID, nil))
	input.ID = a.ID
	input.Summary = ""
	_, err = s.Save(input)
	require.Error(t, err)
	public, err := s.FindPublicBySlug(input.Slug)
	require.NoError(t, err)
	require.Equal(t, "技术摘要", public.Summary)
}

func TestContentSaveAcceptsExistingLocalMediaAndRejectsOtherImages(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	media := example.ExaFileUploadAndDownload{Name: "封面", Url: "uploads/file/cover.png", IsServerUploaded: true}
	require.NoError(t, db.Create(&media).Error)
	input := article("local-cover")
	input.CoverImageURL = media.Url
	_, err := svc.NewArticleService(db).Save(input)
	require.NoError(t, err)
	input.Slug = "unknown-cover"
	input.CoverImageURL = "https://untrusted.example.test/cover.png"
	_, err = svc.NewArticleService(db).Save(input)
	require.Error(t, err)
	_, err = svc.NewSiteProfileService(db).Save(req.SaveSiteProfileReq{AvatarURL: media.Url, ContactChannels: []model.ContactChannel{{Kind: "qrCode", Label: "公开二维码", Value: media.Url, IsPublic: true}}})
	require.NoError(t, err)
}

func TestContentSaveOnlyAcceptsMediaLibraryImagesInBody(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.AutoMigrate(&example.ExaFileUploadAndDownload{}))
	media := example.ExaFileUploadAndDownload{Name: "架构图", Url: "uploads/file/arch.png", IsServerUploaded: true}
	require.NoError(t, db.Create(&media).Error)
	articles := svc.NewArticleService(db)
	cases := svc.NewCaseStudyService(db)

	input := article("body-media")
	input.ContentMarkdown = "## 架构\n\n![架构图](uploads/file/arch.png)\n\n```md\n![示例](https://example.test/a.png)\n```"
	_, err := articles.Save(input)
	require.NoError(t, err)

	for i, tc := range []struct{ body, message string }{
		{"![外链](https://untrusted.example.test/a.png)", "正文只能插入媒体库中的图片，请先上传到媒体库再用工具栏插入：「https://untrusted.example.test/a.png」"},
		{"![未登记](uploads/file/missing.png)", "正文的图片不在媒体库中（可能已删除，或不是通过上传加入媒体库）：「uploads/file/missing.png」"},
		{"![绝对路径](/api/uploads/file/arch.png)", "「/api/uploads/file/arch.png」"},
		{"![svg](uploads/file/arch.svg)", "「uploads/file/arch.svg」"},
		{`<img src="uploads/file/arch.png">`, "正文不支持 HTML 图片标签"},
		{"![ok](uploads/file/arch.png) ![a](uploads/file/missing.png) ![b](https://x.test/b.png) ![c](https://x.test/b.png)", "「https://x.test/b.png」（共 2 张不符合）"},
	} {
		input := article(fmt.Sprintf("body-reject-%d", i))
		input.ContentMarkdown = tc.body
		_, err := articles.Save(input)
		require.Error(t, err, tc.body)
		require.True(t, svc.IsValidationError(err), tc.body)
		require.Contains(t, err.Error(), tc.message)
	}

	caseInput := caseStudy("case-body-media")
	caseInput.Solution = "方案\n![架构图](uploads/file/arch.png)"
	_, err = cases.Save(caseInput)
	require.NoError(t, err)
	caseInput = caseStudy("case-body-reject")
	caseInput.ResultMetrics = "![外链](https://untrusted.example.test/a.png)"
	_, err = cases.Save(caseInput)
	require.Error(t, err)
	require.Contains(t, err.Error(), "成果指标")
}
