package blog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	"github.com/stretchr/testify/require"
)

func fetchGitee(t *testing.T, handler http.HandlerFunc) (GitHubRepoInfo, error) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewGiteeHTTPClient(srv.URL, srv.Client()).FetchRepository(context.Background(),
		RepositoryRef{Owner: "Owner", Repo: "Repo", Platform: PlatformGitee})
}

func TestGiteeFetchMapsFields(t *testing.T) {
	info, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/repos/Owner/Repo", r.URL.Path)
		require.Equal(t, "blog-project-sync", r.Header.Get("User-Agent"))
		_, _ = w.Write([]byte(`{"description":"d","language":"Go","homepage":"https://x.example.com","stargazers_count":12,"forks_count":3,"pushed_at":"2026-12-01T08:00:00+08:00"}`))
	})
	require.NoError(t, err)
	require.Equal(t, "d", info.Description)
	require.Equal(t, "Go", info.Language)
	require.Equal(t, "https://x.example.com", info.HomepageURL)
	require.Equal(t, 12, info.Stars)
	require.Equal(t, 3, info.Forks)
	require.Empty(t, info.Topics)
	require.NotNil(t, info.PushedAt)
	require.True(t, info.PushedAt.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)))
}

func TestGiteeFetchErrorMapping(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		notFound bool
		code     string
	}{
		{"not found", http.StatusNotFound, `{"message":"Not Found Project"}`, true, ""},
		{"too many", http.StatusTooManyRequests, `{}`, false, model.SyncErrorRateLimited},
		{"rate limit 403", http.StatusForbidden, `{"message":"Rate Limit Exceeded"}`, false, model.SyncErrorRateLimited},
		{"plain 403", http.StatusForbidden, `{"message":"Forbidden"}`, false, model.SyncErrorForbidden},
		{"server error", http.StatusInternalServerError, `{}`, false, model.SyncErrorBadResponse},
		{"not json", http.StatusOK, `<html>`, false, model.SyncErrorBadResponse},
		{"too large", http.StatusOK, `{"description":"` + strings.Repeat("x", githubMaxBody) + `"}`, false, model.SyncErrorBadResponse},
	}
	for _, c := range cases {
		_, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		var fetchErr *GitHubFetchError
		require.ErrorAs(t, err, &fetchErr, c.name)
		require.Equal(t, c.notFound, fetchErr.NotFound, c.name)
		require.Equal(t, c.code, fetchErr.Code, c.name)
	}
}

func TestGiteeFetchDropsUnsafeHomepage(t *testing.T) {
	for _, homepage := range []string{"ftp://x.example.com", "javascript:alert(1)"} {
		info, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"homepage":"` + homepage + `"}`))
		})
		require.NoError(t, err)
		require.Equal(t, "", info.HomepageURL, homepage)
	}
}

func TestGiteeFetchTreatsExhaustedQuotaAsRateLimited(t *testing.T) {
	_, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Forbidden"}`))
	})
	var fetchErr *GitHubFetchError
	require.ErrorAs(t, err, &fetchErr)
	require.Equal(t, model.SyncErrorRateLimited, fetchErr.Code)
}

func TestGiteeFetchArchivedAndLabels(t *testing.T) {
	info, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"archived":true,"status":"开始","topics":null,"project_labels":[{"id":1,"name":"java工具","ident":"java工具"},{"name":" "},{"name":"b"},{"name":"c"},{"name":"d"},{"name":"e"},{"name":"f"}]}`))
	})
	require.NoError(t, err)
	require.True(t, info.Archived)
	require.Equal(t, []string{"java工具", "b", "c", "d", "e"}, info.Topics)
}

// Gitee's status ("开始" / "暂停" / "关闭") is a project-management label, not
// the read-only archive: actively maintained repositories report "关闭".
func TestGiteeFetchClosedStatusIsNotArchived(t *testing.T) {
	info, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"archived":null,"status":"关闭","project_labels":[]}`))
	})
	require.NoError(t, err)
	require.False(t, info.Archived)
	require.Empty(t, info.Topics)
}

func TestGiteeFetchKeepsHTTPAndBareHomepage(t *testing.T) {
	for homepage, want := range map[string]string{
		"http://x.example.com": "http://x.example.com",
		"owner.gitee.io/repo":  "https://owner.gitee.io/repo",
	} {
		info, err := fetchGitee(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"homepage":"` + homepage + `"}`))
		})
		require.NoError(t, err, homepage)
		require.Equal(t, want, info.HomepageURL, homepage)
	}
}
