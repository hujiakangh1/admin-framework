package blog

import (
	"regexp"
	"strings"
)

// Platform is the code host a repository lives on.
type Platform string

const (
	PlatformGitHub Platform = "github"
	PlatformGitee  Platform = "gitee"
)

var (
	githubOwnerPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9]|-[A-Za-z0-9]){0,38}$`)
	githubRepoPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	// Gitee names stay within the existing column widths: owner fits the
	// 39-character column and repo leaves room for the "gitee:" key prefix.
	giteeOwnerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,38}$`)
	giteeRepoPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,94}$`)
	githubPrefixes    = []string{"https://github.com/", "https://www.github.com/", "github.com/", "www.github.com/"}
	giteePrefixes     = []string{"https://gitee.com/", "https://www.gitee.com/", "gitee.com/", "www.gitee.com/"}
)

// RepositoryRef names one repository, keeping the owner's casing. A zero
// Platform means GitHub.
type RepositoryRef struct {
	Owner    string
	Repo     string
	Platform Platform
}

func (r RepositoryRef) isGitee() bool { return r.Platform == PlatformGitee }

// Key is the case-insensitive identity used for duplicate checks. GitHub keys
// keep their original form so existing rows need no migration.
func (r RepositoryRef) Key() string {
	key := strings.ToLower(r.Owner + "/" + r.Repo)
	if r.isGitee() {
		return "gitee:" + key
	}
	return key
}

func (r RepositoryRef) URL() string {
	if r.isGitee() {
		return "https://gitee.com/" + r.Owner + "/" + r.Repo
	}
	return "https://github.com/" + r.Owner + "/" + r.Repo
}

// PlatformName is the host's display name.
func (r RepositoryRef) PlatformName() string {
	if r.isGitee() {
		return "Gitee"
	}
	return "GitHub"
}

func errInvalidRepository() error {
	return invalid("仓库地址格式无效，请填写 github.com 或 gitee.com 的仓库地址")
}

func trimPrefix(value string, prefixes []string) (string, bool) {
	lower := strings.ToLower(value)
	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, prefix) {
			return value[len(prefix):], true
		}
	}
	return value, false
}

// ParseRepository accepts owner/repo (GitHub), a github.com or gitee.com
// address with or without https:// and www., with an optional trailing slash
// or .git suffix.
func ParseRepository(input string) (RepositoryRef, error) {
	value := strings.TrimSpace(input)
	if strings.ContainsAny(value, "?#@ \t\r\n") {
		return RepositoryRef{}, errInvalidRepository()
	}
	platform := PlatformGitHub
	if rest, ok := trimPrefix(value, giteePrefixes); ok {
		value, platform = rest, PlatformGitee
	} else if rest, ok := trimPrefix(value, githubPrefixes); ok {
		value = rest
	} else if strings.Contains(value, "://") {
		return RepositoryRef{}, errInvalidRepository()
	}
	value = strings.TrimSuffix(value, "/")
	value = strings.TrimSuffix(value, ".git")
	parts := strings.Split(value, "/")
	if len(parts) != 2 {
		return RepositoryRef{}, errInvalidRepository()
	}
	owner, repo := parts[0], parts[1]
	ownerPattern, repoPattern := githubOwnerPattern, githubRepoPattern
	if platform == PlatformGitee {
		ownerPattern, repoPattern = giteeOwnerPattern, giteeRepoPattern
	}
	if !ownerPattern.MatchString(owner) || !repoPattern.MatchString(repo) || repo == "." || repo == ".." {
		return RepositoryRef{}, errInvalidRepository()
	}
	return RepositoryRef{Owner: owner, Repo: repo, Platform: platform}, nil
}
