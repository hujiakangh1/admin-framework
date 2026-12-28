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
		"owner/repo":                     {"owner", "repo", PlatformGitHub},
		"github.com/Owner/Repo.js":       {"Owner", "Repo.js", PlatformGitHub},
		"https://github.com/a-b/c_d/":    {"a-b", "c_d", PlatformGitHub},
		"https://github.com/a/b.git":     {"a", "b", PlatformGitHub},
		"  https://www.github.com/a/b  ": {"a", "b", PlatformGitHub},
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
		require.Equal(t, repositoryFormatMessage, err.Error())
	}
}

const repositoryFormatMessage = "仓库地址格式无效，请填写 github.com 或 gitee.com 的仓库地址"

func TestParseRepositoryGitee(t *testing.T) {
	ok := map[string]RepositoryRef{
		"https://gitee.com/Owner/Repo.git":               {"Owner", "Repo", PlatformGitee},
		"gitee.com/Owner/Repo/":                          {"Owner", "Repo", PlatformGitee},
		"https://www.gitee.com/a_b/c.d":                  {"a_b", "c.d", PlatformGitee},
		"www.gitee.com/a/b":                              {"a", "b", PlatformGitee},
		"HTTPS://Gitee.com/a/" + strings.Repeat("r", 94): {"a", strings.Repeat("r", 94), PlatformGitee},
	}
	for input, want := range ok {
		got, err := ParseRepository(input)
		require.NoError(t, err, input)
		require.Equal(t, want, got, input)
	}
	ref, err := ParseRepository("https://gitee.com/Owner/Repo")
	require.NoError(t, err)
	require.Equal(t, "gitee:owner/repo", ref.Key())
	require.Equal(t, "https://gitee.com/Owner/Repo", ref.URL())
}

func TestParseRepositoryGiteeRejects(t *testing.T) {
	bad := []string{"http://gitee.com/a/b", "https://gitee.com/a", "https://gitee.com/a/b?x=1",
		"gitee.com/a/" + strings.Repeat("x", 95), "https://gitee.com/a/..", "https://gitee.com/a/b/c",
		"https://user@gitee.com/a/b", "gitee.com/" + strings.Repeat("o", 40) + "/b", "https://gitee.com/-a/b"}
	for _, input := range bad {
		_, err := ParseRepository(input)
		require.Error(t, err, input)
		require.Equal(t, repositoryFormatMessage, err.Error(), input)
	}
}

func TestParseRepositoryBareStaysGitHub(t *testing.T) {
	ref, err := ParseRepository("owner/repo")
	require.NoError(t, err)
	require.Equal(t, PlatformGitHub, ref.Platform)
	require.Equal(t, "owner/repo", ref.Key())
	require.Equal(t, "https://github.com/owner/repo", ref.URL())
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
	require.NoError(t, db.AutoMigrate(&blogModel.Article{}, &blogModel.CaseStudy{}, &blogModel.SiteProfile{}, &blogModel.SlugReservation{}, &blogModel.VisitorLink{}, &blogModel.Visit{}, &blogModel.VisitPage{}))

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
