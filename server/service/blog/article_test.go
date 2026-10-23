package blog_test

import (
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
)

func TestArticleServicePublicDetailDoesNotRevealDraft(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	_, err := service.Save(blogReq.SaveArticleReq{
		Title: "draft", Slug: "draft-article", Summary: "summary", ContentMarkdown: "# draft",
	})
	require.NoError(t, err)

	_, err = service.FindPublicBySlug("draft-article")
	require.EqualError(t, err, blogService.ErrPublicContentNotFound.Error())
}

func TestArticleServicePublishAndOfflineChangesPublicVisibility(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	article, err := service.Save(blogReq.SaveArticleReq{
		Title: "published", Slug: "published-article", Summary: "summary", ContentMarkdown: "# safe",
	})
	require.NoError(t, err)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)
	require.NoError(t, service.Publish(article.ID, &publishedAt))
	got, err := service.FindPublicBySlug("published-article")
	require.NoError(t, err)
	require.Equal(t, "published-article", got.Slug)
	require.NoError(t, service.Offline(article.ID))
	_, err = service.FindPublicBySlug("published-article")
	require.ErrorIs(t, err, blogService.ErrPublicContentNotFound)
}

func TestArticleServiceCannotPublishWithoutRequiredContent(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	article, err := service.Save(blogReq.SaveArticleReq{
		Title: "draft", Slug: "draft-article", ContentMarkdown: "# draft",
	})
	require.NoError(t, err)

	err = service.Publish(article.ID, nil)
	require.EqualError(t, err, "发布文章缺少：摘要")
}

func TestArticleServicePublicListOnlyIncludesPublishedFeaturedArticles(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	publishedAt := time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)

	featured, err := service.Save(blogReq.SaveArticleReq{
		Title: "featured", Slug: "featured-article", Summary: "summary", ContentMarkdown: "# featured", Featured: true,
	})
	require.NoError(t, err)
	normal, err := service.Save(blogReq.SaveArticleReq{
		Title: "normal", Slug: "normal-article", Summary: "summary", ContentMarkdown: "# normal",
	})
	require.NoError(t, err)
	draft, err := service.Save(blogReq.SaveArticleReq{
		Title: "draft", Slug: "draft-article", Summary: "summary", ContentMarkdown: "# draft", Featured: true,
	})
	require.NoError(t, err)
	require.NoError(t, service.Publish(featured.ID, &publishedAt))
	require.NoError(t, service.Publish(normal.ID, &publishedAt))

	featuredOnly := true
	result, err := service.ListPublic(blogReq.PublicListReq{Featured: &featuredOnly})
	require.NoError(t, err)
	articles := result.List.([]blogRes.PublicArticleSummary)
	require.Len(t, articles, 1)
	require.Equal(t, featured.Slug, articles[0].Slug)

	result, err = service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	articles = result.List.([]blogRes.PublicArticleSummary)
	require.Len(t, articles, 2)
	require.NotEqual(t, draft.Slug, articles[0].Slug)
	require.NotEqual(t, draft.Slug, articles[1].Slug)
}

func TestArticleServicePublicDetailIsIndistinguishableForMissingAndDraftContent(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	_, err := service.Save(blogReq.SaveArticleReq{
		Title: "draft", Slug: "draft-article", Summary: "summary", ContentMarkdown: "# draft",
	})
	require.NoError(t, err)

	_, draftErr := service.FindPublicBySlug("draft-article")
	_, missingErr := service.FindPublicBySlug("missing-article")
	require.ErrorIs(t, draftErr, blogService.ErrPublicContentNotFound)
	require.ErrorIs(t, missingErr, blogService.ErrPublicContentNotFound)
}

func TestArticleServiceUsesUTCWhenPublishing(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewArticleService(db)
	article, err := service.Save(blogReq.SaveArticleReq{
		Title: "article", Slug: "utc-article", Summary: "summary", ContentMarkdown: "# article",
	})
	require.NoError(t, err)
	publishedAt := time.Date(2026, 10, 21, 20, 0, 0, 0, time.FixedZone("CST", 8*60*60))
	require.NoError(t, service.Publish(article.ID, &publishedAt))

	admin, err := service.FindAdminByID(article.ID)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC), *admin.PublishedAt)
	require.Equal(t, blog.PublicationStatusPublished, admin.Status)
}
