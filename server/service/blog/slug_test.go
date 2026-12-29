package blog_test

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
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
		&blog.GitHubProject{},
		&blog.VisitorLink{}, &blog.Visit{}, &blog.VisitPage{},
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

func TestReserveSlugUsesAtomicInsertThenCurrentReadForDuplicateRecovery(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, blogService.ReserveSlug(db, "atomic-reservation", "article", 7))

	var operations []string
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("slug-test:record-create", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "blog_slug_reservations" {
			operations = append(operations, "create")
		}
	}))
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("slug-test:record-query", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "blog_slug_reservations" {
			if _, locked := tx.Statement.Clauses["FOR"]; locked {
				operations = append(operations, "current-read")
				return
			}
			operations = append(operations, "consistent-read")
		}
	}))

	require.NoError(t, blogService.ReserveSlug(db, "atomic-reservation", "article", 7))
	require.Equal(t, []string{"create", "current-read"}, operations)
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

// Set BLOG_TEST_MYSQL_DSN to a disposable MySQL database to exercise the
// REPEATABLE READ snapshot that used to return a raw duplicate-key error.
func TestReserveSlugMySQLRepeatableReadDuplicateRecovery(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("BLOG_TEST_MYSQL_DSN is not set")
	}

	prefix := fmt.Sprintf("blog_slug_test_%d_", time.Now().UnixNano())
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{TablePrefix: prefix},
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(2)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&blog.SlugReservation{}))
	t.Cleanup(func() { _ = db.Migrator().DropTable(&blog.SlugReservation{}) })

	tx := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	// Establish a missing-row consistent-read snapshot before the other writer
	// commits the reservation.
	var count int64
	require.NoError(t, tx.Model(&blog.SlugReservation{}).Where("slug = ?", "repeatable-slug").Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, blogService.ReserveSlug(db, "repeatable-slug", "article", 7))

	// The duplicate path must use a current read rather than the stale snapshot.
	require.NoError(t, blogService.ReserveSlug(tx, "repeatable-slug", "article", 7))
	err = blogService.ReserveSlug(tx, "repeatable-slug", "case", 9)
	require.EqualError(t, err, "slug 已被文章或案例使用")
	require.NoError(t, tx.Commit().Error)

	require.NoError(t, db.Model(&blog.SlugReservation{}).Where("slug = ?", "repeatable-slug").Count(&count).Error)
	require.Equal(t, int64(1), count)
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
