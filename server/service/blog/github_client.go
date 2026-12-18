package blog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
)

const (
	DefaultGitHubAPIBaseURL = "https://api.github.com"
	githubUserAgent         = "blog-project-sync"
	githubFetchTimeout      = 10 * time.Second
	githubMaxBody           = 1 << 20
	githubMaxDescription    = 500
	githubMaxTopics         = 5
)

// GitHubRepoInfo is the subset of repository metadata the blog displays.
type GitHubRepoInfo struct {
	Description string
	Language    string
	HomepageURL string
	Stars       int
	Forks       int
	Topics      []string
	Archived    bool
	PushedAt    *time.Time
}

// GitHubFetchError classifies a failed fetch without carrying the URL or the
// remote body.
type GitHubFetchError struct {
	NotFound bool
	Code     string
}

func (e *GitHubFetchError) Error() string {
	if e.NotFound {
		return "github fetch not_found"
	}
	return "github fetch " + e.Code
}

type GitHubClient interface {
	FetchRepository(ctx context.Context, ref RepositoryRef) (GitHubRepoInfo, error)
}

type githubHTTPClient struct {
	baseURL string
	client  *http.Client
}

func NewGitHubHTTPClient(baseURL string, client *http.Client) GitHubClient {
	if client == nil {
		client = &http.Client{}
	}
	return &githubHTTPClient{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

type githubRepoPayload struct {
	Description *string    `json:"description"`
	Language    *string    `json:"language"`
	Homepage    *string    `json:"homepage"`
	Stars       int        `json:"stargazers_count"`
	Forks       int        `json:"forks_count"`
	Topics      []string   `json:"topics"`
	Archived    bool       `json:"archived"`
	PushedAt    *time.Time `json:"pushed_at"`
}

func (c *githubHTTPClient) FetchRepository(ctx context.Context, ref RepositoryRef) (GitHubRepoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, githubFetchTimeout)
	defer cancel()
	target := c.baseURL + "/repos/" + url.PathEscape(ref.Owner) + "/" + url.PathEscape(ref.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorNetwork}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", githubUserAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorNetwork}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return GitHubRepoInfo{}, &GitHubFetchError{NotFound: true}
	case resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode == http.StatusForbidden && isRateLimited(resp.Header)):
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorRateLimited}
	case resp.StatusCode == http.StatusForbidden:
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorForbidden}
	case resp.StatusCode != http.StatusOK:
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	body, fetchErr := readLimitedBody(resp)
	if fetchErr != nil {
		return GitHubRepoInfo{}, fetchErr
	}
	var payload githubRepoPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	return GitHubRepoInfo{
		Description: truncateRunes(strings.TrimSpace(deref(payload.Description)), githubMaxDescription),
		Language:    truncateRunes(deref(payload.Language), 64),
		HomepageURL: safeHomepageURL(deref(payload.Homepage)),
		Stars:       payload.Stars,
		Forks:       payload.Forks,
		Topics:      cleanTopics(payload.Topics),
		Archived:    payload.Archived,
		PushedAt:    payload.PushedAt,
	}, nil
}

// readLimitedBody reads at most githubMaxBody bytes; a larger body is a bad
// response, a timeout while reading a network error.
func readLimitedBody(resp *http.Response) ([]byte, *GitHubFetchError) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, githubMaxBody+1))
	if err != nil {
		var netErr interface{ Timeout() bool }
		if errors.As(err, &netErr) {
			return nil, &GitHubFetchError{Code: model.SyncErrorNetwork}
		}
		return nil, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	if len(body) > githubMaxBody {
		return nil, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	return body, nil
}

// isRateLimited follows GitHub's documented signals: an exhausted primary
// limit sets X-RateLimit-Remaining to 0, a secondary limit sends Retry-After.
// Any other 403 means access was refused, for example a blocked repository.
func isRateLimited(header http.Header) bool {
	return header.Get("X-RateLimit-Remaining") == "0" || header.Get("Retry-After") != ""
}

// cleanTopics trims and drops blank topics, keeping at most githubMaxTopics.
func cleanTopics(raw []string) []string {
	topics := []string{}
	for _, topic := range raw {
		if topic = strings.TrimSpace(topic); topic != "" && len(topics) < githubMaxTopics {
			topics = append(topics, truncateRunes(topic, 50))
		}
	}
	return topics
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func truncateRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

// bareHomepage matches a scheme-less homepage such as "demo.example.com" or
// "owner.gitee.io/repo": a dotted host name, an optional port, then a path,
// query or fragment.
var bareHomepage = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?)*\.[A-Za-z][A-Za-z0-9-]*[A-Za-z0-9](?::[0-9]{1,5})?(?:[/?#].*)?$`)

// safeHomepageURL keeps absolute http(s) links with a host and no user info,
// and turns a bare host such as "demo.example.com" into an https link. Any
// other scheme (javascript:, data:, ftp: ...) and anything else is dropped.
func safeHomepageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 1024 || strings.ContainsAny(raw, "\\\r\n\t ") {
		return ""
	}
	if !strings.Contains(raw, "://") {
		if !bareHomepage.MatchString(raw) {
			return ""
		}
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil {
		return ""
	}
	if scheme := strings.ToLower(parsed.Scheme); scheme != "https" && scheme != "http" {
		return ""
	}
	return raw
}
