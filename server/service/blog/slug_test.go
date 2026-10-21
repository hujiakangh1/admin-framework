package blog_test

import (
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newBlogTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(
		&blog.Article{}, &blog.CaseStudy{},
		&blog.SiteProfile{}, &blog.SlugReservation{},
	))
	t.Cleanup(func() { _ = sqlDB.Close() })

	return db
}

func TestReserveSlugRejectsCaseSlugAlreadyReservedByArticle(t *testing.T) {
	db := newBlogTestDB(t)
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	article := blog.Article{Title: "BOS", Slug: "bos-plugin", Status: blog.PublicationStatusDraft}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, blogService.ReserveSlug(db, article.Slug, "article", article.ID))

	err := blogService.ReserveSlug(db, "bos-plugin", "case", 99)
	require.EqualError(t, err, "slug 已被文章或案例使用")
	require.NoError(t, db.Create(&blog.CaseStudy{
		Title: "bad", Slug: "bos-plugin", Status: blog.PublicationStatusDraft,
		PublishedAt: &now,
	}).Error)
}

func TestReserveSlugIsIdempotentForSameResource(t *testing.T) {
	db := newBlogTestDB(t)

	require.NoError(t, blogService.ReserveSlug(db, "bos-plugin", "article", 7))
	require.NoError(t, blogService.ReserveSlug(db, "bos-plugin", "article", 7))

	var count int64
	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", "bos-plugin").Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestReplaceReservationRemovesOldDraftReservation(t *testing.T) {
	db := newBlogTestDB(t)
	article := blog.Article{
		Title:  "Draft",
		Slug:   "draft-article",
		Status: blog.PublicationStatusDraft,
	}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, blogService.ReserveSlug(db, article.Slug, "article", article.ID))

	require.NoError(t, blogService.ReplaceReservation(db, article.Slug, "new-draft-article", "article", article.ID))

	var oldCount, newCount int64
	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", article.Slug).Count(&oldCount).Error)
	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", "new-draft-article").Count(&newCount).Error)
	require.Zero(t, oldCount)
	require.Equal(t, int64(1), newCount)
}

func TestReplaceReservationKeepsPublishedSlugReserved(t *testing.T) {
	db := newBlogTestDB(t)
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	article := blog.Article{
		Title:       "Published",
		Slug:        "published-article",
		Status:      blog.PublicationStatusPublished,
		PublishedAt: &now,
	}
	require.NoError(t, db.Create(&article).Error)
	require.NoError(t, blogService.ReserveSlug(db, article.Slug, "article", article.ID))

	require.NoError(t, blogService.ReplaceReservation(db, article.Slug, "new-published-article", "article", article.ID))

	var oldCount, newCount int64
	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", article.Slug).Count(&oldCount).Error)
	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", "new-published-article").Count(&newCount).Error)
	require.Equal(t, int64(1), oldCount)
	require.Equal(t, int64(1), newCount)
}

func TestValidateSlugNormalizesOnlyValidKebabCase(t *testing.T) {
	slug, err := blogService.ValidateSlug("  bos-plugin-v2 ")
	require.NoError(t, err)
	require.Equal(t, "bos-plugin-v2", slug)

	for _, invalid := range []string{"Bos-Plugin", "bos_plugin", "-bos", "bos-", ""} {
		_, err = blogService.ValidateSlug(invalid)
		require.EqualError(t, err, "slug 必须为 2-120 位小写 kebab-case")
	}
}
