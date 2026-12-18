package blog

import (
	"errors"
	"strings"
	"sync"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MaxGitHubProjects = 30

// projectCreateMu serializes project creation so the limit check and the
// insert act as one step: under MySQL's repeatable read two concurrent
// transactions would otherwise both count 29 and both insert. The deployment
// runs a single API process, which this covers.
var projectCreateMu sync.Mutex

const githubProjectOrder = "sort_order ASC, stars DESC, id ASC"

type GitHubProjectService struct{ db *gorm.DB }

func NewGitHubProjectService(db *gorm.DB) *GitHubProjectService {
	return &GitHubProjectService{db: db}
}

func validateProjectFields(req blogReq.SaveGitHubProjectReq) (RepositoryRef, string, error) {
	ref, err := ParseRepository(req.RepositoryURL)
	if err != nil {
		return RepositoryRef{}, "", err
	}
	description := strings.TrimSpace(req.CustomDescription)
	if strings.ContainsAny(description, "\r\n") {
		return RepositoryRef{}, "", invalid("自定义简介不能换行")
	}
	if err := bounded(description, 300, "自定义简介"); err != nil {
		return RepositoryRef{}, "", err
	}
	if req.SortOrder < -100000 || req.SortOrder > 100000 {
		return RepositoryRef{}, "", invalid("排序超出范围")
	}
	return ref, description, nil
}

// Save creates or updates a project. repositoryChanged reports whether the
// caller should sync now; changing the repository clears earlier sync data.
func (s *GitHubProjectService) Save(req blogReq.SaveGitHubProjectReq) (blogRes.AdminGitHubProject, bool, error) {
	ref, description, err := validateProjectFields(req)
	if err != nil {
		return blogRes.AdminGitHubProject{}, false, err
	}
	if req.ID == 0 {
		projectCreateMu.Lock()
		defer projectCreateMu.Unlock()
	}
	var project blog.GitHubProject
	changed := false
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if req.ID == 0 {
			var count int64
			if err := tx.Model(&blog.GitHubProject{}).Count(&count).Error; err != nil {
				return err
			}
			if count >= MaxGitHubProjects {
				return invalid("开源项目最多 30 个")
			}
			project = blog.GitHubProject{SyncStatus: blog.SyncStatusPending, TopicsJSON: "[]"}
		} else if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&project, req.ID).Error; err != nil {
			return err
		}
		var duplicates int64
		if err := tx.Model(&blog.GitHubProject{}).Where("full_name_key = ? AND id <> ?", ref.Key(), project.ID).Count(&duplicates).Error; err != nil {
			return err
		}
		if duplicates > 0 {
			return errDuplicateRepository()
		}
		changed = project.ID == 0 || project.FullNameKey != ref.Key()
		if changed && project.ID != 0 {
			resetSyncData(&project)
		}
		project.Platform, project.Owner, project.Repo, project.FullNameKey = string(ref.Platform), ref.Owner, ref.Repo, ref.Key()
		project.CustomDescription = description
		project.SortOrder = req.SortOrder
		project.IsPublic = req.IsPublic
		project.Featured = req.IsPublic && req.Featured
		return tx.Save(&project).Error
	})
	if isDuplicateKeyError(err) {
		err = errDuplicateRepository()
	}
	if err != nil {
		return blogRes.AdminGitHubProject{}, false, err
	}
	return toAdminGitHubProject(project), changed, nil
}

func errDuplicateRepository() error { return invalid("仓库已存在") }

// isDuplicateKeyError catches the unique-index race that the in-transaction
// check cannot: MySQL reports error 1062 "Duplicate entry", SQLite "UNIQUE".
func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "duplicate entry") || strings.Contains(message, "error 1062") || strings.Contains(message, "unique constraint")
}

func resetSyncData(project *blog.GitHubProject) {
	project.GitHubDescription, project.Language, project.HomepageURL = "", "", ""
	project.Stars, project.Forks, project.Archived = 0, 0, false
	project.TopicsJSON = "[]"
	project.PushedAt, project.SyncedAt, project.LastAttemptAt = nil, nil, nil
	project.SyncStatus, project.SyncError = blog.SyncStatusPending, ""
}

func (s *GitHubProjectService) Delete(id uint) error {
	return s.db.Unscoped().Delete(&blog.GitHubProject{}, id).Error
}

func (s *GitHubProjectService) FindAdminByID(id uint) (blogRes.AdminGitHubProject, error) {
	var project blog.GitHubProject
	if err := s.db.First(&project, id).Error; err != nil {
		return blogRes.AdminGitHubProject{}, err
	}
	return toAdminGitHubProject(project), nil
}

func (s *GitHubProjectService) ListAdmin(req blogReq.AdminProjectListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.GitHubProject{})
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var projects []blog.GitHubProject
	if err := query.Order(githubProjectOrder).Scopes(req.Paginate()).Find(&projects).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.AdminGitHubProject, len(projects))
	for i := range projects {
		list[i] = toAdminGitHubProject(projects[i])
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *GitHubProjectService) ListPublic(req blogReq.PublicListReq) (commonRes.PageResult, error) {
	query := s.db.Model(&blog.GitHubProject{}).
		Where("is_public = ? AND sync_status <> ? AND synced_at IS NOT NULL", true, blog.SyncStatusNotFound)
	if req.Featured != nil {
		query = query.Where("featured = ?", *req.Featured)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	var projects []blog.GitHubProject
	if err := query.Order(githubProjectOrder).Scopes(req.Paginate()).Find(&projects).Error; err != nil {
		return commonRes.PageResult{}, err
	}
	list := make([]blogRes.PublicGitHubProject, len(projects))
	for i := range projects {
		list[i] = toPublicGitHubProject(projects[i])
	}
	return commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func toPublicGitHubProject(project blog.GitHubProject) blogRes.PublicGitHubProject {
	ref := refOf(project)
	description := project.CustomDescription
	if description == "" {
		description = project.GitHubDescription
	}
	topics, err := decodeStrings(project.TopicsJSON)
	if err != nil || topics == nil {
		topics = []string{}
	}
	return blogRes.PublicGitHubProject{
		Platform:    string(ref.Platform),
		Owner:       project.Owner,
		Name:        project.Repo,
		URL:         ref.URL(),
		Description: description,
		Language:    project.Language,
		Stars:       project.Stars,
		Forks:       project.Forks,
		Topics:      topics,
		HomepageURL: safeHomepageURL(project.HomepageURL),
		Archived:    project.Archived,
		PushedAt:    project.PushedAt,
		Featured:    project.Featured,
	}
}

// refOf names a stored project's repository; rows saved before platforms
// existed have an empty or "github" platform and stay on GitHub.
func refOf(project blog.GitHubProject) RepositoryRef {
	platform := PlatformGitHub
	if Platform(project.Platform) == PlatformGitee {
		platform = PlatformGitee
	}
	return RepositoryRef{Owner: project.Owner, Repo: project.Repo, Platform: platform}
}

func toAdminGitHubProject(project blog.GitHubProject) blogRes.AdminGitHubProject {
	public := toPublicGitHubProject(project)
	return blogRes.AdminGitHubProject{
		PublicGitHubProject: public,
		ID:                  project.ID,
		RepositoryURL:       public.URL,
		CustomDescription:   project.CustomDescription,
		GitHubDescription:   project.GitHubDescription,
		SortOrder:           project.SortOrder,
		IsPublic:            project.IsPublic,
		SyncStatus:          project.SyncStatus,
		SyncError:           project.SyncError,
		SyncedAt:            project.SyncedAt,
		LastAttemptAt:       project.LastAttemptAt,
		CreatedAt:           project.CreatedAt,
		UpdatedAt:           project.UpdatedAt,
	}
}
