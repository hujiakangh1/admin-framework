package initialize

import (
	"context"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestEnsureTablesCreatesAndRequiresBlogTables(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.WithValue(context.Background(), "db", db)
	initializer := &ensureTables{}
	_, err = initializer.MigrateTable(ctx)
	require.NoError(t, err)

	blogTables := []struct {
		name  string
		model interface{}
	}{
		{name: "articles", model: &blog.Article{}},
		{name: "case studies", model: &blog.CaseStudy{}},
		{name: "site profiles", model: &blog.SiteProfile{}},
		{name: "slug reservations", model: &blog.SlugReservation{}},
		{name: "visitor links", model: &blog.VisitorLink{}},
		{name: "visits", model: &blog.Visit{}},
		{name: "visit pages", model: &blog.VisitPage{}},
	}

	for _, table := range blogTables {
		assert.Truef(t, db.Migrator().HasTable(table.model),
			"%s table should be created during initialization", table.name)
	}
	require.True(t, initializer.TableCreated(ctx))

	for _, table := range blogTables {
		require.NoError(t, db.Migrator().DropTable(table.model))
		assert.Falsef(t, initializer.TableCreated(ctx),
			"%s table should be required by initialization", table.name)
		require.NoError(t, db.AutoMigrate(table.model))
	}
}
