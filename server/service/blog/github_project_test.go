package blog_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func saveProject(t *testing.T, service *blogService.GitHubProjectService, req blogReq.SaveGitHubProjectReq) blogRes.AdminGitHubProject {
	t.Helper()
	project, _, err := service.Save(req)
	require.NoError(t, err)
	return project
}

func TestSaveCreatesPendingProject(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	project, changed, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, blog.SyncStatusPending, project.SyncStatus)
	require.Equal(t, "https://github.com/owner/repo", project.RepositoryURL)
	require.Equal(t, "https://github.com/owner/repo", project.URL)
	require.Equal(t, "owner", project.Owner)
	require.Equal(t, "repo", project.Name)
	require.Equal(t, []string{}, project.Topics)
}

func TestSaveForcesFeaturedOffWhenNotPublic(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	project := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo", Featured: true})
	require.False(t, project.Featured)
}

func TestSaveRejectsDuplicateRepositoryCaseInsensitive(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	first := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	_, _, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "https://github.com/OWNER/repo.git"})
	require.EqualError(t, err, "仓库已存在")
	require.True(t, blogService.IsValidationError(err))
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{ID: first.ID, RepositoryURL: "Owner/Repo", SortOrder: 2})
	require.NoError(t, err)
}

func TestSaveRejectsThirtyFirstProject(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	var last blogRes.AdminGitHubProject
	for i := 0; i < blogService.MaxGitHubProjects; i++ {
		last = saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: fmt.Sprintf("owner/repo%d", i)})
	}
	_, _, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/extra"})
	require.EqualError(t, err, "开源项目最多 30 个")
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{ID: last.ID, RepositoryURL: "owner/renamed"})
	require.NoError(t, err)
}

func TestSaveValidatesDescriptionAndSortOrder(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	_, _, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "a/b", CustomDescription: strings.Repeat("字", 301)})
	require.EqualError(t, err, "自定义简介超出长度限制")
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "a/b", CustomDescription: "a\nb"})
	require.EqualError(t, err, "自定义简介不能换行")
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "a/b", SortOrder: 100001})
	require.EqualError(t, err, "排序超出范围")
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "a/b", SortOrder: -100001})
	require.EqualError(t, err, "排序超出范围")
	_, _, err = service.Save(blogReq.SaveGitHubProjectReq{ID: 999, RepositoryURL: "a/b"})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func markSynced(t *testing.T, db *gorm.DB, id uint, status string, stars int, synced bool) {
	t.Helper()
	updates := map[string]interface{}{"sync_status": status, "stars": stars, "github_description": "from github", "topics_json": `["go"]`}
	if synced {
		updates["synced_at"] = time.Now().UTC()
	}
	require.NoError(t, db.Model(&blog.GitHubProject{}).Where("id = ?", id).Updates(updates).Error)
}

func TestUpdateChangingRepositoryResetsSyncData(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewGitHubProjectService(db)
	project := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	markSynced(t, db, project.ID, blog.SyncStatusOK, 7, true)

	updated, changed, err := service.Save(blogReq.SaveGitHubProjectReq{ID: project.ID, RepositoryURL: "owner/repo", CustomDescription: "mine"})
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, 7, updated.Stars)
	require.NotNil(t, updated.SyncedAt)

	updated, changed, err = service.Save(blogReq.SaveGitHubProjectReq{ID: project.ID, RepositoryURL: "owner/other"})
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, 0, updated.Stars)
	require.Empty(t, updated.GitHubDescription)
	require.Equal(t, []string{}, updated.Topics)
	require.Nil(t, updated.SyncedAt)
	require.Equal(t, blog.SyncStatusPending, updated.SyncStatus)
}

func TestListPublicFiltersAndOrders(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewGitHubProjectService(db)
	visible := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/visible", IsPublic: true, SortOrder: 1})
	hidden := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/hidden"})
	missing := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/missing", IsPublic: true})
	never := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/never", IsPublic: true})
	failed := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/failed", IsPublic: true, Featured: true, SortOrder: 1})
	markSynced(t, db, visible.ID, blog.SyncStatusOK, 5, true)
	markSynced(t, db, hidden.ID, blog.SyncStatusOK, 5, true)
	markSynced(t, db, missing.ID, blog.SyncStatusNotFound, 5, true)
	markSynced(t, db, never.ID, blog.SyncStatusFailed, 0, false)
	markSynced(t, db, failed.ID, blog.SyncStatusFailed, 9, true)

	result, err := service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	list := result.List.([]blogRes.PublicGitHubProject)
	require.Equal(t, int64(2), result.Total)
	require.Equal(t, []string{"failed", "visible"}, []string{list[0].Name, list[1].Name})

	featured := true
	result, err = service.ListPublic(blogReq.PublicListReq{Featured: &featured})
	require.NoError(t, err)
	list = result.List.([]blogRes.PublicGitHubProject)
	require.Len(t, list, 1)
	require.Equal(t, "failed", list[0].Name)
	require.Equal(t, []string{"go"}, list[0].Topics)
}

func TestPublicProjectDescriptionFallback(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewGitHubProjectService(db)
	custom := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/custom", IsPublic: true, CustomDescription: " mine ", SortOrder: 1})
	plain := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "o/plain", IsPublic: true, SortOrder: 2})
	markSynced(t, db, custom.ID, blog.SyncStatusOK, 1, true)
	markSynced(t, db, plain.ID, blog.SyncStatusOK, 1, true)

	result, err := service.ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	list := result.List.([]blogRes.PublicGitHubProject)
	require.Equal(t, "mine", list[0].Description)
	require.Equal(t, "from github", list[1].Description)
}

func TestPublicProjectJSONHasNoPrivateFields(t *testing.T) {
	raw, err := json.Marshal(blogRes.PublicGitHubProject{})
	require.NoError(t, err)
	var fields map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &fields))
	for _, key := range []string{"id", "isPublic", "syncStatus", "syncedAt", "syncError", "customDescription"} {
		require.NotContains(t, fields, key)
	}
	for _, key := range []string{"owner", "name", "url", "description", "language", "stars", "forks", "topics", "homepageUrl", "archived", "pushedAt", "featured"} {
		require.Contains(t, fields, key)
	}
}

func TestDeleteAllowsReAdd(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	project := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	require.NoError(t, service.Delete(project.ID))
	_, err := service.FindAdminByID(project.ID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
}

func TestListAdminIncludesPrivateProjects(t *testing.T) {
	service := blogService.NewGitHubProjectService(newBlogTestDB(t))
	saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	result, err := service.ListAdmin(blogReq.AdminProjectListReq{})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Total)
	require.Len(t, result.List.([]blogRes.AdminGitHubProject), 1)
}

// TestSaveConcurrentCreatesRespectLimit races two creates at the last free
// slot. Each slows down just before its insert, so without serialization both
// pass the count check (MySQL's repeatable read lets both see 29) and the
// table ends up with 31 projects.
func TestSaveConcurrentCreatesRespectLimit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "race.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&blog.GitHubProject{}))
	service := blogService.NewGitHubProjectService(db)
	for i := 0; i < blogService.MaxGitHubProjects-1; i++ {
		saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: fmt.Sprintf("owner/repo%d", i)})
	}

	var mu sync.Mutex
	inside, maxInside := 0, 0
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:slow_create", func(*gorm.DB) {
		mu.Lock()
		inside++
		if inside > maxInside {
			maxInside = inside
		}
		mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		inside--
		mu.Unlock()
	}))

	start := make(chan struct{})
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			<-start
			_, _, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: fmt.Sprintf("owner/extra%d", i)})
			errs <- err
		}(i)
	}
	close(start)
	var failures []string
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			failures = append(failures, err.Error())
		}
	}
	require.Equal(t, 1, maxInside, "two creates passed the limit check at once")
	require.Equal(t, []string{"开源项目最多 30 个"}, failures)
	var total int64
	require.NoError(t, db.Model(&blog.GitHubProject{}).Count(&total).Error)
	require.EqualValues(t, blogService.MaxGitHubProjects, total)
}

func TestSaveAllowsSameNameOnBothPlatforms(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewGitHubProjectService(db)
	github := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo"})
	gitee := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "https://gitee.com/owner/repo"})
	_, _, err := service.Save(blogReq.SaveGitHubProjectReq{RepositoryURL: "gitee.com/OWNER/REPO"})
	require.EqualError(t, err, "仓库已存在")

	require.Equal(t, "github", github.Platform)
	require.Equal(t, "https://github.com/owner/repo", github.URL)
	require.Equal(t, "gitee", gitee.Platform)
	require.Equal(t, "https://gitee.com/owner/repo", gitee.URL)
	require.Equal(t, "https://gitee.com/owner/repo", gitee.RepositoryURL)
	var platforms []string
	require.NoError(t, db.Model(&blog.GitHubProject{}).Order("id").Pluck("platform", &platforms).Error)
	require.Equal(t, []string{"github", "gitee"}, platforms)
}

func TestSaveSwitchingPlatformResetsSyncData(t *testing.T) {
	db := newBlogTestDB(t)
	service := blogService.NewGitHubProjectService(db)
	project := saveProject(t, service, blogReq.SaveGitHubProjectReq{RepositoryURL: "owner/repo", IsPublic: true})
	now := time.Now()
	require.NoError(t, db.Model(&blog.GitHubProject{}).Where("id = ?", project.ID).
		Updates(map[string]interface{}{"stars": 5, "sync_status": blog.SyncStatusOK, "synced_at": now}).Error)

	switched, changed, err := service.Save(blogReq.SaveGitHubProjectReq{ID: project.ID, RepositoryURL: "gitee.com/owner/repo", IsPublic: true})
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "gitee", switched.Platform)
	require.Equal(t, 0, switched.Stars)
	require.Equal(t, blog.SyncStatusPending, switched.SyncStatus)
	require.Nil(t, switched.SyncedAt)
}

func TestExistingRowsDefaultToGitHub(t *testing.T) {
	db := newBlogTestDB(t)
	require.NoError(t, db.Exec(`INSERT INTO blog_github_projects (created_at, updated_at, owner, repo, full_name_key, is_public, sync_status) VALUES (?, ?, 'Old', 'Repo', 'old/repo', true, 'pending')`, time.Now(), time.Now()).Error)
	page, err := blogService.NewGitHubProjectService(db).ListAdmin(blogReq.AdminProjectListReq{})
	require.NoError(t, err)
	list := page.List.([]blogRes.AdminGitHubProject)
	require.Len(t, list, 1)
	require.Equal(t, "github", list[0].Platform)
	require.Equal(t, "https://github.com/Old/Repo", list[0].URL)
}
