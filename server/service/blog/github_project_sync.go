package blog

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blog "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var ErrSyncAllRunning = invalid("全部同步正在进行，请稍后刷新")

var githubSyncColumns = []string{
	"github_description", "language", "stars", "forks", "topics_json", "homepage_url",
	"archived", "pushed_at", "sync_status", "sync_error", "synced_at", "last_attempt_at",
}

// GitHubProjectSyncer copies GitHub metadata into the sync-only columns. One
// project syncs at most once at a time, and only one full sync runs at once.
type GitHubProjectSyncer struct {
	db     *gorm.DB
	client GitHubClient
	now    func() time.Time
	pause  time.Duration
	locks  *syncLocks
}

// syncLocks is kept apart from the syncer so that a syncer created for a
// re-initialised database can take over the locks of the one it replaces.
type syncLocks struct {
	mu         sync.Mutex
	running    map[uint]chan struct{} // closed when that project's sync ends
	allRunning atomic.Bool
}

func newSyncLocks() *syncLocks {
	return &syncLocks{running: map[uint]chan struct{}{}}
}

func NewGitHubProjectSyncer(db *gorm.DB, client GitHubClient) *GitHubProjectSyncer {
	return &GitHubProjectSyncer{db: db, client: client, now: time.Now, pause: time.Second, locks: newSyncLocks()}
}

// tryLock claims the project's sync slot, or reports that another sync holds
// it together with a channel that closes when that sync ends.
func (s *GitHubProjectSyncer) tryLock(id uint) (bool, <-chan struct{}) {
	s.locks.mu.Lock()
	defer s.locks.mu.Unlock()
	if done, busy := s.locks.running[id]; busy {
		return false, done
	}
	s.locks.running[id] = make(chan struct{})
	return true, nil
}

func (s *GitHubProjectSyncer) unlock(id uint) {
	s.locks.mu.Lock()
	defer s.locks.mu.Unlock()
	close(s.locks.running[id])
	delete(s.locks.running, id)
}

var (
	defaultSyncerMu sync.Mutex
	defaultSyncer   *GitHubProjectSyncer
)

// GitHubProjectSyncerFor shares one syncer between the admin API and the
// timer for the current database. When the database is re-initialised the new
// syncer keeps the old one's locks, so a sync still running on the old
// connection blocks a second sync-all and syncs of the same project.
func GitHubProjectSyncerFor(db *gorm.DB) *GitHubProjectSyncer {
	defaultSyncerMu.Lock()
	defer defaultSyncerMu.Unlock()
	if defaultSyncer == nil || defaultSyncer.db != db {
		next := NewGitHubProjectSyncer(db, NewPlatformClient(
			NewGitHubHTTPClient(DefaultGitHubAPIBaseURL, nil),
			NewGiteeHTTPClient(DefaultGiteeAPIBaseURL, nil),
		))
		if defaultSyncer != nil {
			next.locks = defaultSyncer.locks
		}
		defaultSyncer = next
	}
	return defaultSyncer
}

func (s *GitHubProjectSyncer) SyncOne(ctx context.Context, id uint) (blogRes.AdminGitHubProject, error) {
	if ok, _ := s.tryLock(id); !ok {
		return blogRes.AdminGitHubProject{}, invalid("该项目正在同步，请稍后")
	}
	return s.syncLocked(ctx, id)
}

// SyncAfterSave syncs a project whose repository was just saved. Unlike
// SyncOne it waits for a sync already running on the project, which may be
// fetching the replaced repository and whose result is then discarded, so the
// new repository is never silently left unsynced. It gives up when ctx ends.
func (s *GitHubProjectSyncer) SyncAfterSave(ctx context.Context, id uint) (blogRes.AdminGitHubProject, error) {
	for {
		ok, done := s.tryLock(id)
		if ok {
			return s.syncLocked(ctx, id)
		}
		select {
		case <-done:
		case <-ctx.Done():
			return blogRes.AdminGitHubProject{}, ctx.Err()
		}
	}
}

// syncLocked runs with the project's sync slot held and releases it.
func (s *GitHubProjectSyncer) syncLocked(ctx context.Context, id uint) (blogRes.AdminGitHubProject, error) {
	defer s.unlock(id)
	var project blog.GitHubProject
	if err := s.db.WithContext(ctx).First(&project, id).Error; err != nil {
		return blogRes.AdminGitHubProject{}, err
	}
	if err := s.syncProject(ctx, project); err != nil {
		return blogRes.AdminGitHubProject{}, err
	}
	return NewGitHubProjectService(s.db).FindAdminByID(id)
}

// syncProject returns an error only when the database write fails; GitHub
// failures are recorded on the row.
func (s *GitHubProjectSyncer) syncProject(ctx context.Context, project blog.GitHubProject) error {
	ref := refOf(project)
	info, fetchErr := s.client.FetchRepository(ctx, ref)
	now := s.now().UTC()
	updates := map[string]interface{}{"last_attempt_at": now}
	columns := []string{"sync_status", "sync_error", "last_attempt_at"}
	var classified *GitHubFetchError
	switch {
	case fetchErr == nil:
		topics, _ := json.Marshal(info.Topics)
		if info.Topics == nil {
			topics = []byte("[]")
		}
		updates["github_description"] = info.Description
		updates["language"] = info.Language
		updates["stars"] = info.Stars
		updates["forks"] = info.Forks
		updates["topics_json"] = blog.LongText(topics)
		updates["homepage_url"] = info.HomepageURL
		updates["archived"] = info.Archived
		updates["pushed_at"] = info.PushedAt
		updates["sync_status"] = blog.SyncStatusOK
		updates["sync_error"] = ""
		updates["synced_at"] = now
		columns = githubSyncColumns
	case errors.As(fetchErr, &classified) && classified.NotFound:
		updates["sync_status"], updates["sync_error"] = blog.SyncStatusNotFound, ""
	case errors.As(fetchErr, &classified):
		updates["sync_status"], updates["sync_error"] = blog.SyncStatusFailed, classified.Code
	default:
		updates["sync_status"], updates["sync_error"] = blog.SyncStatusFailed, blog.SyncErrorNetwork
		if global.GVA_LOG != nil {
			global.GVA_LOG.Warn("开源项目同步请求失败", zap.String("repository", ref.Key()), zap.String("error", "unclassified"))
		}
	}
	// The repository key guard drops results for a repository the admin has
	// replaced while the request was in flight.
	return s.db.WithContext(context.WithoutCancel(ctx)).Model(&blog.GitHubProject{}).
		Where("id = ? AND full_name_key = ?", project.ID, project.FullNameKey).
		Select(columns).Updates(updates).Error
}

// SyncAll syncs every project in turn, continuing past individual failures.
func (s *GitHubProjectSyncer) SyncAll(ctx context.Context) error {
	if !s.locks.allRunning.CompareAndSwap(false, true) {
		return ErrSyncAllRunning
	}
	defer s.locks.allRunning.Store(false)
	return s.syncAll(ctx)
}

func (s *GitHubProjectSyncer) syncAll(ctx context.Context) error {
	var projects []blog.GitHubProject
	if err := s.db.WithContext(ctx).Order("id ASC").Find(&projects).Error; err != nil {
		return err
	}
	var firstErr error
	for i, project := range projects {
		if i > 0 && s.pause > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.pause):
			}
		}
		if ok, _ := s.tryLock(project.ID); !ok {
			continue
		}
		err := s.syncProject(ctx, project)
		s.unlock(project.ID)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SyncAllRunning reports whether a sync of every project is in progress.
func (s *GitHubProjectSyncer) SyncAllRunning() bool {
	return s.locks.allRunning.Load()
}

// StartSyncAll runs SyncAll in the background so the request returns at once.
func (s *GitHubProjectSyncer) StartSyncAll() error {
	if !s.locks.allRunning.CompareAndSwap(false, true) {
		return ErrSyncAllRunning
	}
	go func() {
		defer s.locks.allRunning.Store(false)
		if err := s.syncAll(context.Background()); err != nil && global.GVA_LOG != nil {
			global.GVA_LOG.Error("开源项目同步失败", zap.Error(err))
		}
	}()
	return nil
}
