package blog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
)

// DefaultGiteeAPIBaseURL is Gitee's public OpenAPI v5; no token is sent.
const DefaultGiteeAPIBaseURL = "https://gitee.com/api/v5"

type giteeHTTPClient struct {
	baseURL string
	client  *http.Client
}

func NewGiteeHTTPClient(baseURL string, client *http.Client) GitHubClient {
	if client == nil {
		client = &http.Client{}
	}
	return &giteeHTTPClient{baseURL: strings.TrimRight(baseURL, "/"), client: client}
}

type giteeRepoPayload struct {
	Description *string    `json:"description"`
	Language    *string    `json:"language"`
	Homepage    *string    `json:"homepage"`
	Stars       int        `json:"stargazers_count"`
	Forks       int        `json:"forks_count"`
	PushedAt    *time.Time `json:"pushed_at"`
	// Archived is null on most repositories. Gitee's status field ("开始" /
	// "暂停" / "关闭") is a project-management label, not a read-only
	// archive: actively maintained repositories report "关闭", so it is not
	// read.
	Archived      *bool `json:"archived"`
	ProjectLabels []struct {
		Name string `json:"name"`
	} `json:"project_labels"`
}

type giteeErrorPayload struct {
	Message string `json:"message"`
}

func (c *giteeHTTPClient) FetchRepository(ctx context.Context, ref RepositoryRef) (GitHubRepoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, githubFetchTimeout)
	defer cancel()
	target := c.baseURL + "/repos/" + url.PathEscape(ref.Owner) + "/" + url.PathEscape(ref.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorNetwork}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", githubUserAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorNetwork}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return GitHubRepoInfo{}, &GitHubFetchError{NotFound: true}
	case resp.StatusCode == http.StatusTooManyRequests:
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorRateLimited}
	case resp.StatusCode == http.StatusForbidden:
		return GitHubRepoInfo{}, &GitHubFetchError{Code: giteeForbiddenCode(resp)}
	case resp.StatusCode != http.StatusOK:
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	body, fetchErr := readLimitedBody(resp)
	if fetchErr != nil {
		return GitHubRepoInfo{}, fetchErr
	}
	var payload giteeRepoPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorBadResponse}
	}
	// Gitee's topics field is null; its tags come as project_labels.
	labels := make([]string, 0, len(payload.ProjectLabels))
	for _, label := range payload.ProjectLabels {
		labels = append(labels, label.Name)
	}
	return GitHubRepoInfo{
		Description: truncateRunes(strings.TrimSpace(deref(payload.Description)), githubMaxDescription),
		Language:    truncateRunes(deref(payload.Language), 64),
		HomepageURL: safeHomepageURL(deref(payload.Homepage)),
		Stars:       payload.Stars,
		Forks:       payload.Forks,
		PushedAt:    payload.PushedAt,
		Topics:      cleanTopics(labels),
		Archived:    payload.Archived != nil && *payload.Archived,
	}, nil
}

// giteeForbiddenCode tells Gitee's rate limit from other refusals: Gitee
// sends the same X-RateLimit-Remaining header as GitHub, and its limit
// message mentions "rate limit".
func giteeForbiddenCode(resp *http.Response) string {
	if isRateLimited(resp.Header) {
		return model.SyncErrorRateLimited
	}
	body, fetchErr := readLimitedBody(resp)
	var payload giteeErrorPayload
	if fetchErr == nil && json.Unmarshal(body, &payload) == nil &&
		strings.Contains(strings.ToLower(payload.Message), "rate limit") {
		return model.SyncErrorRateLimited
	}
	return model.SyncErrorForbidden
}

// platformClient sends each repository to its host's client.
type platformClient struct {
	github GitHubClient
	gitee  GitHubClient
}

// NewPlatformClient routes Gitee repositories to gitee and all others to github.
func NewPlatformClient(github, gitee GitHubClient) GitHubClient {
	return &platformClient{github: github, gitee: gitee}
}

func (c *platformClient) FetchRepository(ctx context.Context, ref RepositoryRef) (GitHubRepoInfo, error) {
	if ref.Platform == PlatformGitee {
		return c.gitee.FetchRepository(ctx, ref)
	}
	return c.github.FetchRepository(ctx, ref)
}
