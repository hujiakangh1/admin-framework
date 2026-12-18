package blog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func fetchFrom(t *testing.T, handler http.HandlerFunc) (GitHubRepoInfo, error, string) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	info, err := NewGitHubHTTPClient(srv.URL, srv.Client()).FetchRepository(context.Background(), RepositoryRef{Owner: "Owner", Repo: "Repo"})
	return info, err, srv.URL
}

func TestFetchMapsRepository(t *testing.T) {
	info, err, _ := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/repos/Owner/Repo", r.URL.Path)
		require.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
		require.Equal(t, "blog-project-sync", r.Header.Get("User-Agent"))
		_, _ = w.Write([]byte(`{"description":"d","language":"Go","stargazers_count":12,"forks_count":3,"topics":["a","b","c","d","e","f"],"homepage":"https://demo.example.com","archived":true,"pushed_at":"2026-12-01T08:00:00Z"}`))
	})
	require.NoError(t, err)
	require.Equal(t, "d", info.Description)
	require.Equal(t, "Go", info.Language)
	require.Equal(t, 12, info.Stars)
	require.Equal(t, 3, info.Forks)
	require.Equal(t, []string{"a", "b", "c", "d", "e"}, info.Topics)
	require.True(t, info.Archived)
	require.Equal(t, "https://demo.example.com", info.HomepageURL)
	require.NotNil(t, info.PushedAt)
	require.True(t, info.PushedAt.Equal(time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)))
}

func TestFetchTruncatesDescription(t *testing.T) {
	info, err, _ := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"description":"` + strings.Repeat("字", 600) + `"}`))
	})
	require.NoError(t, err)
	require.Equal(t, 500, utf8.RuneCountInString(info.Description))
	require.NotNil(t, info.Topics)
}

func TestFetchDropsUnsafeHomepage(t *testing.T) {
	for _, homepage := range []string{"javascript:alert(1)", "https://u:p@x.com", "   ", "https://"} {
		info, err, _ := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"homepage":"` + homepage + `"}`))
		})
		require.NoError(t, err, homepage)
		require.Empty(t, info.HomepageURL, homepage)
	}
}

func requireFetchError(t *testing.T, err error, notFound bool, code string, serverURL string) {
	t.Helper()
	var fetchErr *GitHubFetchError
	require.True(t, errors.As(err, &fetchErr), "%v", err)
	require.Equal(t, notFound, fetchErr.NotFound)
	require.Equal(t, code, fetchErr.Code)
	require.NotContains(t, err.Error(), serverURL)
	require.NotContains(t, err.Error(), "127.0.0.1")
}

func TestFetchErrorMapping(t *testing.T) {
	cases := []struct {
		status   int
		body     string
		notFound bool
		code     string
	}{
		{http.StatusNotFound, `{}`, true, ""},
		{http.StatusForbidden, `{}`, false, "forbidden"},
		{http.StatusTooManyRequests, `{}`, false, "rate_limited"},
		{http.StatusInternalServerError, `secret body`, false, "bad_response"},
		{http.StatusOK, `not json`, false, "bad_response"},
	}
	for _, c := range cases {
		_, err, url := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		})
		requireFetchError(t, err, c.notFound, c.code, url)
		require.NotContains(t, err.Error(), "secret body")
	}
}

func TestFetchNetworkFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	_, err := NewGitHubHTTPClient(url, nil).FetchRepository(context.Background(), RepositoryRef{Owner: "a", Repo: "b"})
	requireFetchError(t, err, false, "network", url)
}

func TestFetchRejectsOversizedBody(t *testing.T) {
	_, err, url := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"description":"` + strings.Repeat("a", 1<<20) + `"}`))
	})
	requireFetchError(t, err, false, "bad_response", url)
}

func TestFetchTreats403AsRateLimitOnlyWithRateLimitHeaders(t *testing.T) {
	for name, header := range map[string][2]string{
		"primary limit exhausted": {"X-RateLimit-Remaining", "0"},
		"secondary limit":         {"Retry-After", "60"},
	} {
		_, err, url := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(header[0], header[1])
			w.WriteHeader(http.StatusForbidden)
		})
		t.Run(name, func(t *testing.T) { requireFetchError(t, err, false, "rate_limited", url) })
	}
	_, err, url := fetchFrom(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "42")
		w.WriteHeader(http.StatusForbidden)
	})
	requireFetchError(t, err, false, "forbidden", url)
}

func TestSafeHomepageURL(t *testing.T) {
	keep := map[string]string{
		"https://demo.example.com":        "https://demo.example.com",
		" https://demo.example.com/a?b ":  "https://demo.example.com/a?b",
		"http://demo.example.com":         "http://demo.example.com",
		"HTTP://Demo.example.com/x":       "HTTP://Demo.example.com/x",
		"demo.example.com":                "https://demo.example.com",
		"owner.gitee.io/repo":             "https://owner.gitee.io/repo",
		"www.example.cn:8080/docs#intro":  "https://www.example.cn:8080/docs#intro",
		"xn--fiqs8s.example.com/path?q=1": "https://xn--fiqs8s.example.com/path?q=1",
	}
	for raw, want := range keep {
		require.Equal(t, want, safeHomepageURL(raw), raw)
	}
	for _, raw := range []string{
		"", "   ", "javascript:alert(1)", "JavaScript:alert(1)", "data:text/html,x",
		"vbscript:x", "mailto:a@b.com", "ftp://x.example.com", "//x.example.com",
		"https://u:p@x.com", "u:p@x.example.com", "https://", "http://", "localhost",
		"example", "example.com:abc", "a b.com", "x.example.com\\evil", "/relative/path",
		"example.com:8080:9", ".example.com",
	} {
		require.Equal(t, "", safeHomepageURL(raw), raw)
	}
}
