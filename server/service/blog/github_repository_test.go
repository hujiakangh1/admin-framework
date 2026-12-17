package blog

import (
	"errors"
	"strings"
	"testing"

	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestParseRepository(t *testing.T) {
	ok := map[string]RepositoryRef{
		"owner/repo":                     {"owner", "repo"},
		"github.com/Owner/Repo.js":       {"Owner", "Repo.js"},
		"https://github.com/a-b/c_d/":    {"a-b", "c_d"},
		"https://github.com/a/b.git":     {"a", "b"},
		"  https://www.github.com/a/b  ": {"a", "b"},
	}
	for input, want := range ok {
		got, err := ParseRepository(input)
		require.NoError(t, err, input)
		require.Equal(t, want, got, input)
	}
	bad := []string{"", "a", "a/b/c", "https://gitlab.com/a/b", "http://github.com/a/b",
		"https://user@github.com/a/b", "a/..", "a/.", "-a/b", "a--b/c?x=1", "https://github.com/a/b#x",
		strings.Repeat("a", 40) + "/b", "a/" + strings.Repeat("b", 101)}
	for _, input := range bad {
		_, err := ParseRepository(input)
		require.Error(t, err, input)
		require.True(t, IsValidationError(err), input)
		require.Equal(t, "仓库地址格式无效，请填写 github.com/用户名/仓库名", err.Error())
	}
}

func TestRepositoryRefKeyAndURL(t *testing.T) {
	ref := RepositoryRef{Owner: "Owner", Repo: "Repo"}
	require.Equal(t, "owner/repo", ref.Key())
	require.Equal(t, "https://github.com/Owner/Repo", ref.URL())
}

func TestMissingBlogSchemaReportsGitHubProjectsTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&blogModel.Article{}, &blogModel.CaseStudy{}, &blogModel.SiteProfile{}, &blogModel.SlugReservation{}))

	missing, err := MissingBlogSchema(db)
	require.NoError(t, err)
	require.Equal(t, []string{"blog_github_projects"}, missing)
}

func TestIsDuplicateKeyErrorRecognisesMySQLAndSQLite(t *testing.T) {
	require.True(t, isDuplicateKeyError(errors.New("Error 1062 (23000): Duplicate entry 'owner/repo' for key 'blog_github_projects.idx_blog_github_projects_full_name_key'")))
	require.True(t, isDuplicateKeyError(errors.New("UNIQUE constraint failed: blog_github_projects.full_name_key")))
	require.True(t, isDuplicateKeyError(gorm.ErrDuplicatedKey))
	require.False(t, isDuplicateKeyError(errors.New("connection refused")))
	require.False(t, isDuplicateKeyError(nil))
}
