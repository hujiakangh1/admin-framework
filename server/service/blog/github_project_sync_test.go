package blog

import (
	"context"
	"sync"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fakeGitHubClient struct {
	mu     sync.Mutex
	calls  map[string]int
	before func(ref RepositoryRef)
	result func(ref RepositoryRef) (GitHubRepoInfo, error)
}

func (f *fakeGitHubClient) FetchRepository(_ context.Context, ref RepositoryRef) (GitHubRepoInfo, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[ref.Key()]++
	f.mu.Unlock()
	if f.before != nil {
		f.before(ref)
	}
	return f.result(ref)
}

func (f *fakeGitHubClient) count(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[key]
}

var syncNow = time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

func newSyncTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.GitHubProject{}))
	return db
}

func newTestSyncer(db *gorm.DB, client GitHubClient) *GitHubProjectSyncer {
	syncer := NewGitHubProjectSyncer(db, client)
	syncer.now = func() time.Time { return syncNow }
	syncer.pause = 0
	return syncer
}

func addProject(t *testing.T, db *gorm.DB, repo string, public bool) blogRes.AdminGitHubProject {
	t.Helper()
	project, _, err := NewGitHubProjectService(db).Save(blogReq.SaveGitHubProjectReq{RepositoryURL: repo, IsPublic: public})
	require.NoError(t, err)
	return project
}

func okInfo(stars int) GitHubRepoInfo {
	pushed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return GitHubRepoInfo{Description: "desc", Language: "Go", Stars: stars, Forks: 2, Topics: []string{"erp"}, HomepageURL: "https://demo.example.com", PushedAt: &pushed}
}

func TestSyncOneSuccessUpdatesSyncColumns(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	syncer := newTestSyncer(db, &fakeGitHubClient{result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(12), nil }})

	got, err := syncer.SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusOK, got.SyncStatus)
	require.Empty(t, got.SyncError)
	require.Equal(t, 12, got.Stars)
	require.Equal(t, 2, got.Forks)
	require.Equal(t, "Go", got.Language)
	require.Equal(t, []string{"erp"}, got.Topics)
	require.Equal(t, "desc", got.GitHubDescription)
	require.Equal(t, "https://demo.example.com", got.HomepageURL)
	require.NotNil(t, got.PushedAt)
	require.True(t, got.SyncedAt.Equal(syncNow))
	require.True(t, got.LastAttemptAt.Equal(syncNow))
}

func TestSyncWritesOnlySyncColumns(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	client := &fakeGitHubClient{
		before: func(RepositoryRef) {
			require.NoError(t, db.Model(&model.GitHubProject{}).Where("id = ?", project.ID).
				Updates(map[string]interface{}{"custom_description": "edited", "sort_order": 9}).Error)
		},
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(3), nil },
	}
	got, err := newTestSyncer(db, client).SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, "edited", got.CustomDescription)
	require.Equal(t, 9, got.SortOrder)
	require.True(t, got.IsPublic)
	require.Equal(t, 3, got.Stars)
}

func TestSyncSkipsWriteWhenRepositoryChangedMeanwhile(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	client := &fakeGitHubClient{
		before: func(RepositoryRef) {
			_, _, err := NewGitHubProjectService(db).Save(blogReq.SaveGitHubProjectReq{ID: project.ID, RepositoryURL: "owner/other", IsPublic: true})
			require.NoError(t, err)
		},
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(3), nil },
	}
	got, err := newTestSyncer(db, client).SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, "other", got.Name)
	require.Equal(t, 0, got.Stars)
	require.Equal(t, model.SyncStatusPending, got.SyncStatus)
}

func TestSyncFailureKeepsPreviousData(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	fail := false
	client := &fakeGitHubClient{result: func(RepositoryRef) (GitHubRepoInfo, error) {
		if fail {
			return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorRateLimited}
		}
		return okInfo(12), nil
	}}
	syncer := newTestSyncer(db, client)
	_, err := syncer.SyncOne(context.Background(), project.ID)
	require.NoError(t, err)

	fail = true
	later := syncNow.Add(time.Hour)
	syncer.now = func() time.Time { return later }
	got, err := syncer.SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusFailed, got.SyncStatus)
	require.Equal(t, model.SyncErrorRateLimited, got.SyncError)
	require.Equal(t, 12, got.Stars)
	require.Equal(t, "Go", got.Language)
	require.True(t, got.SyncedAt.Equal(syncNow))
	require.True(t, got.LastAttemptAt.Equal(later))

	list, err := NewGitHubProjectService(db).ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	require.Equal(t, int64(1), list.Total)
}

func TestSyncNotFoundHidesFromPublicButKeepsData(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	missing := false
	syncer := newTestSyncer(db, &fakeGitHubClient{result: func(RepositoryRef) (GitHubRepoInfo, error) {
		if missing {
			return GitHubRepoInfo{}, &GitHubFetchError{NotFound: true}
		}
		return okInfo(12), nil
	}})
	_, err := syncer.SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	missing = true
	got, err := syncer.SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusNotFound, got.SyncStatus)
	require.Equal(t, 12, got.Stars)

	list, err := NewGitHubProjectService(db).ListPublic(blogReq.PublicListReq{})
	require.NoError(t, err)
	require.Equal(t, int64(0), list.Total)
}

func TestSyncUnknownErrorRecordsNetwork(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	got, err := newTestSyncer(db, &fakeGitHubClient{result: func(RepositoryRef) (GitHubRepoInfo, error) {
		return GitHubRepoInfo{}, context.DeadlineExceeded
	}}).SyncOne(context.Background(), project.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusFailed, got.SyncStatus)
	require.Equal(t, model.SyncErrorNetwork, got.SyncError)
}

func TestSyncOneRejectsConcurrentRunForSameProject(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	entered, release := make(chan struct{}), make(chan struct{})
	syncer := newTestSyncer(db, &fakeGitHubClient{
		before: func(RepositoryRef) { close(entered); <-release },
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(1), nil },
	})
	done := make(chan error)
	go func() { _, err := syncer.SyncOne(context.Background(), project.ID); done <- err }()
	<-entered
	_, err := syncer.SyncOne(context.Background(), project.ID)
	require.EqualError(t, err, "该项目正在同步，请稍后")
	require.True(t, IsValidationError(err))
	close(release)
	require.NoError(t, <-done)
}

func TestStartSyncAllRejectsWhileRunning(t *testing.T) {
	db := newSyncTestDB(t)
	addProject(t, db, "owner/a", true)
	addProject(t, db, "owner/b", true)
	entered, release := make(chan struct{}, 2), make(chan struct{})
	client := &fakeGitHubClient{
		before: func(RepositoryRef) { entered <- struct{}{}; <-release },
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(1), nil },
	}
	syncer := newTestSyncer(db, client)
	require.NoError(t, syncer.StartSyncAll())
	<-entered
	require.ErrorIs(t, syncer.StartSyncAll(), ErrSyncAllRunning)
	close(release)
	require.Eventually(t, func() bool { return !syncer.SyncAllRunning() }, 2*time.Second, 10*time.Millisecond)
	require.Equal(t, 1, client.count("owner/a"))
	require.Equal(t, 1, client.count("owner/b"))
}

func TestSyncAllContinuesAfterOneFailure(t *testing.T) {
	db := newSyncTestDB(t)
	a := addProject(t, db, "owner/a", true)
	b := addProject(t, db, "owner/b", true)
	c := addProject(t, db, "owner/c", true)
	syncer := newTestSyncer(db, &fakeGitHubClient{result: func(ref RepositoryRef) (GitHubRepoInfo, error) {
		if ref.Repo == "b" {
			return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorBadResponse}
		}
		return okInfo(1), nil
	}})
	require.NoError(t, syncer.SyncAll(context.Background()))
	service := NewGitHubProjectService(db)
	for id, status := range map[uint]string{a.ID: model.SyncStatusOK, b.ID: model.SyncStatusFailed, c.ID: model.SyncStatusOK} {
		got, err := service.FindAdminByID(id)
		require.NoError(t, err)
		require.Equal(t, status, got.SyncStatus)
	}
}

func TestGitHubProjectSyncerForReusesInstancePerDB(t *testing.T) {
	db := newSyncTestDB(t)
	require.Same(t, GitHubProjectSyncerFor(db), GitHubProjectSyncerFor(db))
	require.NotSame(t, GitHubProjectSyncerFor(db), GitHubProjectSyncerFor(newSyncTestDB(t)))
}

func TestSyncAfterSaveWaitsForInFlightSyncOfOldRepository(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/old", true)
	entered, release := make(chan struct{}), make(chan struct{})
	client := &fakeGitHubClient{
		before: func(ref RepositoryRef) {
			if ref.Key() == "owner/old" {
				close(entered)
				<-release
			}
		},
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(7), nil },
	}
	syncer := newTestSyncer(db, client)
	require.NoError(t, syncer.StartSyncAll())
	<-entered

	// The admin points the project at another repository while the old one
	// is still being fetched.
	_, changed, err := NewGitHubProjectService(db).Save(blogReq.SaveGitHubProjectReq{
		ID: project.ID, RepositoryURL: "owner/new", IsPublic: true,
	})
	require.NoError(t, err)
	require.True(t, changed)

	done := make(chan struct{})
	var synced blogRes.AdminGitHubProject
	var syncErr error
	go func() {
		synced, syncErr = syncer.SyncAfterSave(context.Background(), project.ID)
		close(done)
	}()
	select {
	case <-done:
		t.Fatalf("SyncAfterSave returned before the in-flight sync finished: %v", syncErr)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-done
	require.NoError(t, syncErr)
	require.Equal(t, model.SyncStatusOK, synced.SyncStatus)
	require.Equal(t, "new", synced.Name)
	require.Equal(t, 7, synced.Stars)
	require.Equal(t, 1, client.count("owner/new"))
}

func TestSyncAfterSaveGivesUpWhenContextEnds(t *testing.T) {
	db := newSyncTestDB(t)
	project := addProject(t, db, "owner/repo", true)
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	syncer := newTestSyncer(db, &fakeGitHubClient{
		before: func(RepositoryRef) {
			select {
			case <-entered:
			default:
				close(entered)
			}
			<-release
		},
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(1), nil },
	})
	go func() { _, _ = syncer.SyncOne(context.Background(), project.ID) }()
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := syncer.SyncAfterSave(ctx, project.ID)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// After the database is re-initialised GitHubProjectSyncerFor hands out a new
// syncer; a sync-all still running on the old one must keep blocking a second
// sync-all (and its per-project locks must still hold).
func TestGitHubProjectSyncerForKeepsLocksAcrossDatabaseSwap(t *testing.T) {
	oldDB := newSyncTestDB(t)
	project := addProject(t, oldDB, "owner/repo", true)
	entered, release := make(chan struct{}), make(chan struct{})
	old := GitHubProjectSyncerFor(oldDB)
	old.client = &fakeGitHubClient{
		before: func(RepositoryRef) { close(entered); <-release },
		result: func(RepositoryRef) (GitHubRepoInfo, error) { return okInfo(1), nil },
	}
	old.pause = 0
	require.NoError(t, old.StartSyncAll())
	<-entered
	defer func() {
		close(release)
		require.Eventually(t, func() bool { return !old.SyncAllRunning() }, 2*time.Second, 10*time.Millisecond)
	}()

	newDB := newSyncTestDB(t)
	addProject(t, newDB, "owner/repo", true)
	current := GitHubProjectSyncerFor(newDB)
	require.NotSame(t, old, current)
	require.True(t, current.SyncAllRunning())
	require.ErrorIs(t, current.StartSyncAll(), ErrSyncAllRunning)
	_, err := current.SyncOne(context.Background(), project.ID)
	require.EqualError(t, err, "该项目正在同步，请稍后")
}

func TestSyncAllRoutesByPlatform(t *testing.T) {
	db := newSyncTestDB(t)
	github := addProject(t, db, "owner/repo", true)
	gitee := addProject(t, db, "https://gitee.com/owner/repo", true)
	githubClient := &fakeGitHubClient{result: func(ref RepositoryRef) (GitHubRepoInfo, error) {
		require.Equal(t, PlatformGitHub, ref.Platform)
		return okInfo(1), nil
	}}
	giteeClient := &fakeGitHubClient{result: func(ref RepositoryRef) (GitHubRepoInfo, error) {
		require.Equal(t, PlatformGitee, ref.Platform)
		return GitHubRepoInfo{}, &GitHubFetchError{Code: model.SyncErrorRateLimited}
	}}
	syncer := newTestSyncer(db, NewPlatformClient(githubClient, giteeClient))
	require.NoError(t, syncer.SyncAll(context.Background()))

	require.Equal(t, 1, githubClient.count("owner/repo"))
	require.Equal(t, 1, giteeClient.count("gitee:owner/repo"))
	service := NewGitHubProjectService(db)
	got, err := service.FindAdminByID(github.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusOK, got.SyncStatus)
	got, err = service.FindAdminByID(gitee.ID)
	require.NoError(t, err)
	require.Equal(t, model.SyncStatusFailed, got.SyncStatus)
	require.Equal(t, model.SyncErrorRateLimited, got.SyncError)
}
