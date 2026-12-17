package blog

import (
	"regexp"
	"strings"
)

var (
	githubOwnerPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9]|-[A-Za-z0-9]){0,38}$`)
	githubRepoPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	githubPrefixes     = []string{"https://github.com/", "https://www.github.com/", "github.com/"}
)

// RepositoryRef names one GitHub repository, keeping the owner's casing.
type RepositoryRef struct {
	Owner string
	Repo  string
}

// Key is the case-insensitive identity used for duplicate checks.
func (r RepositoryRef) Key() string { return strings.ToLower(r.Owner + "/" + r.Repo) }

func (r RepositoryRef) URL() string { return "https://github.com/" + r.Owner + "/" + r.Repo }

func errInvalidRepository() error {
	return invalid("仓库地址格式无效，请填写 github.com/用户名/仓库名")
}

// ParseRepository accepts owner/repo, github.com/owner/repo or an HTTPS
// github.com URL, with an optional trailing slash or .git suffix.
func ParseRepository(input string) (RepositoryRef, error) {
	value := strings.TrimSpace(input)
	if strings.ContainsAny(value, "?#@ \t\r\n") {
		return RepositoryRef{}, errInvalidRepository()
	}
	if strings.Contains(value, "://") || strings.HasPrefix(strings.ToLower(value), "github.com/") || strings.HasPrefix(strings.ToLower(value), "www.github.com/") {
		matched := false
		for _, prefix := range githubPrefixes {
			if strings.HasPrefix(strings.ToLower(value), prefix) {
				value = value[len(prefix):]
				matched = true
				break
			}
		}
		if !matched {
			return RepositoryRef{}, errInvalidRepository()
		}
	}
	value = strings.TrimSuffix(value, "/")
	value = strings.TrimSuffix(value, ".git")
	parts := strings.Split(value, "/")
	if len(parts) != 2 {
		return RepositoryRef{}, errInvalidRepository()
	}
	owner, repo := parts[0], parts[1]
	if !githubOwnerPattern.MatchString(owner) || !githubRepoPattern.MatchString(repo) || repo == "." || repo == ".." {
		return RepositoryRef{}, errInvalidRepository()
	}
	return RepositoryRef{Owner: owner, Repo: repo}, nil
}
