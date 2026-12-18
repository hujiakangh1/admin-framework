package blog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	blogModel "github.com/flipped-aurora/gin-vue-admin/server/model/blog"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type failingGitHubClient struct{}

func (failingGitHubClient) FetchRepository(context.Context, blogService.RepositoryRef) (blogService.GitHubRepoInfo, error) {
	return blogService.GitHubRepoInfo{}, &blogService.GitHubFetchError{Code: blogModel.SyncErrorNetwork}
}

func useFailingSyncer(t *testing.T, db *gorm.DB) {
	t.Helper()
	api := &v1.ApiGroupApp.BlogApiGroup.GitHubProjectApi
	previous := api.NewSyncer
	syncer := blogService.NewGitHubProjectSyncer(db, failingGitHubClient{})
	api.NewSyncer = func() *blogService.GitHubProjectSyncer { return syncer }
	t.Cleanup(func() { api.NewSyncer = previous })
}

func decodeResponse(t *testing.T, raw map[string]json.RawMessage) (int, string) {
	t.Helper()
	var code int
	var msg string
	require.NoError(t, json.Unmarshal(raw["code"], &code))
	require.NoError(t, json.Unmarshal(raw["msg"], &msg))
	return code, msg
}

func TestCreateProjectRejectsBodyID(t *testing.T) {
	engine, db := publicBlogRouter(t)
	useFailingSyncer(t, db)
	code, msg := decodeResponse(t, requestJSON(t, engine, http.MethodPost, "/blog/projects", []byte(`{"id":3,"repositoryUrl":"a/b"}`)))
	require.Equal(t, 7, code)
	require.Equal(t, "创建请求不能包含 ID", msg)
}

func TestCreateProjectReturnsValidationMessage(t *testing.T) {
	engine, db := publicBlogRouter(t)
	useFailingSyncer(t, db)
	code, msg := decodeResponse(t, requestJSON(t, engine, http.MethodPost, "/blog/projects", []byte(`{"repositoryUrl":"https://gitlab.com/a/b"}`)))
	require.Equal(t, 7, code)
	require.Equal(t, "仓库地址格式无效，请填写 github.com 或 gitee.com 的仓库地址", msg)
}

func TestCreateProjectSyncFailureStillSaves(t *testing.T) {
	engine, db := publicBlogRouter(t)
	useFailingSyncer(t, db)
	raw := requestJSON(t, engine, http.MethodPost, "/blog/projects", []byte(`{"repositoryUrl":"owner/repo","isPublic":true}`))
	code, _ := decodeResponse(t, raw)
	require.Equal(t, 0, code)
	var data struct {
		ID         uint   `json:"id"`
		SyncStatus string `json:"syncStatus"`
		SyncError  string `json:"syncError"`
	}
	require.NoError(t, json.Unmarshal(raw["data"], &data))
	require.NotZero(t, data.ID)
	require.Equal(t, blogModel.SyncStatusFailed, data.SyncStatus)
	require.Equal(t, blogModel.SyncErrorNetwork, data.SyncError)
}

func TestSyncAllProjectsStartsInBackground(t *testing.T) {
	engine, db := publicBlogRouter(t)
	useFailingSyncer(t, db)
	raw := requestJSON(t, engine, http.MethodPost, "/blog/projects/sync", nil)
	code, msg := decodeResponse(t, raw)
	require.Equal(t, 0, code)
	require.Equal(t, "已开始同步", msg)
	require.JSONEq(t, `{"started":true}`, string(raw["data"]))
}

func TestPublicProjectsSetsNoStore(t *testing.T) {
	engine, _ := publicBlogRouter(t)
	request := httptest.NewRequest(http.MethodGet, "/public/projects", nil)
	writer := httptest.NewRecorder()
	engine.ServeHTTP(writer, request)
	require.Equal(t, "no-store", writer.Header().Get("Cache-Control"))
	var body struct {
		Code int `json:"code"`
		Data struct {
			List []interface{} `json:"list"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(writer.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Empty(t, body.Data.List)
}

// contextAwareGitHubClient fails like a real HTTP fetch when its context is
// already cancelled, and succeeds otherwise.
type contextAwareGitHubClient struct{}

func (contextAwareGitHubClient) FetchRepository(ctx context.Context, _ blogService.RepositoryRef) (blogService.GitHubRepoInfo, error) {
	if ctx.Err() != nil {
		return blogService.GitHubRepoInfo{}, &blogService.GitHubFetchError{Code: blogModel.SyncErrorNetwork}
	}
	return blogService.GitHubRepoInfo{Language: "Go", Stars: 3, Topics: []string{}}, nil
}

func TestCreateProjectSyncSurvivesCancelledRequest(t *testing.T) {
	engine, db := publicBlogRouter(t)
	api := &v1.ApiGroupApp.BlogApiGroup.GitHubProjectApi
	previous := api.NewSyncer
	syncer := blogService.NewGitHubProjectSyncer(db, contextAwareGitHubClient{})
	api.NewSyncer = func() *blogService.GitHubProjectSyncer { return syncer }
	t.Cleanup(func() { api.NewSyncer = previous })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/blog/projects", strings.NewReader(`{"repositoryUrl":"owner/repo","isPublic":true}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(httptest.NewRecorder(), request)

	var project blogModel.GitHubProject
	require.NoError(t, db.Where("full_name_key = ?", "owner/repo").First(&project).Error)
	require.Equal(t, blogModel.SyncStatusOK, project.SyncStatus)
	require.Equal(t, 3, project.Stars)
	require.NotNil(t, project.SyncedAt)
}

// blockingGitHubClient holds every fetch until release is closed, so a test can
// observe the admin list while a sync-all is still running.
type blockingGitHubClient struct{ release chan struct{} }

func (c blockingGitHubClient) FetchRepository(ctx context.Context, _ blogService.RepositoryRef) (blogService.GitHubRepoInfo, error) {
	select {
	case <-c.release:
	case <-ctx.Done():
	}
	return blogService.GitHubRepoInfo{}, &blogService.GitHubFetchError{Code: blogModel.SyncErrorNetwork}
}

func syncAllRunning(t *testing.T, raw map[string]json.RawMessage) bool {
	t.Helper()
	var data struct {
		SyncAllRunning *bool `json:"syncAllRunning"`
	}
	require.NoError(t, json.Unmarshal(raw["data"], &data))
	require.NotNil(t, data.SyncAllRunning, "admin list must report syncAllRunning")
	return *data.SyncAllRunning
}

func TestAdminProjectListReportsSyncAllRunning(t *testing.T) {
	engine, db := publicBlogRouter(t)
	require.NoError(t, db.Create(&blogModel.GitHubProject{Owner: "octo", Repo: "demo", FullNameKey: "octo/demo"}).Error)
	release := make(chan struct{})
	api := &v1.ApiGroupApp.BlogApiGroup.GitHubProjectApi
	previous := api.NewSyncer
	syncer := blogService.NewGitHubProjectSyncer(db, blockingGitHubClient{release: release})
	api.NewSyncer = func() *blogService.GitHubProjectSyncer { return syncer }
	t.Cleanup(func() { api.NewSyncer = previous })

	require.False(t, syncAllRunning(t, requestJSON(t, engine, http.MethodGet, "/blog/projects?page=1&pageSize=100", nil)))

	code, _ := decodeResponse(t, requestJSON(t, engine, http.MethodPost, "/blog/projects/sync", nil))
	require.Equal(t, 0, code)
	raw := requestJSON(t, engine, http.MethodGet, "/blog/projects?page=1&pageSize=100", nil)
	require.True(t, syncAllRunning(t, raw))
	var page struct {
		List  []json.RawMessage `json:"list"`
		Total int64             `json:"total"`
	}
	require.NoError(t, json.Unmarshal(raw["data"], &page))
	require.Len(t, page.List, 1, "list fields stay at the top level of data")
	require.EqualValues(t, 1, page.Total)

	close(release)
	require.Eventually(t, func() bool {
		return !syncAllRunning(t, requestJSON(t, engine, http.MethodGet, "/blog/projects?page=1&pageSize=100", nil))
	}, 2*time.Second, 10*time.Millisecond)
}
