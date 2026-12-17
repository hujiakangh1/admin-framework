package blog

import (
	"context"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type GitHubProjectApi struct {
	// NewSyncer overrides the shared syncer; nil uses the one for GVA_DB.
	NewSyncer func() *blogService.GitHubProjectSyncer
}

func (a *GitHubProjectApi) service() *blogService.GitHubProjectService {
	return blogService.NewGitHubProjectService(global.GVA_DB)
}

func (a *GitHubProjectApi) syncer() *blogService.GitHubProjectSyncer {
	if a.NewSyncer != nil {
		return a.NewSyncer()
	}
	return blogService.GitHubProjectSyncerFor(global.GVA_DB)
}

// ListAdmin
// @Summary 分页查询开源项目
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} commonRes.Response{data=blogRes.AdminProjectListResult{list=[]blogRes.AdminGitHubProject}} "syncAllRunning 为 true 表示全部同步仍在进行"
// @Router /blog/projects [get]
func (a *GitHubProjectApi) ListAdmin(c *gin.Context) {
	var req blogReq.AdminProjectListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	result, err := a.service().ListAdmin(req)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(blogRes.AdminProjectListResult{
		PageResult:     result,
		SyncAllRunning: a.syncer().SyncAllRunning(),
	}, "获取成功", c)
}

// Create
// @Summary 新增开源项目
// @Description 保存后立即从 GitHub 同步一次；同步失败不影响保存，结果见 syncStatus
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body blogReq.SaveGitHubProjectReq true "开源项目"
// @Success 200 {object} commonRes.Response{data=blogRes.AdminGitHubProject}
// @Router /blog/projects [post]
func (a *GitHubProjectApi) Create(c *gin.Context) {
	var req blogReq.SaveGitHubProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	if req.ID != 0 {
		commonRes.FailWithMessage("创建请求不能包含 ID", c)
		return
	}
	a.save(c, req, "创建成功")
}

// FindAdmin
// @Summary 查询开源项目详情
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "项目ID"
// @Success 200 {object} commonRes.Response{data=blogRes.AdminGitHubProject}
// @Router /blog/projects/{id} [get]
func (a *GitHubProjectApi) FindAdmin(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	result, err := a.service().FindAdminByID(id)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// Update
// @Summary 更新开源项目
// @Description 修改仓库地址时清空旧同步数据并立即重新同步
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param id path int true "项目ID"
// @Param data body blogReq.SaveGitHubProjectReq true "开源项目"
// @Success 200 {object} commonRes.Response{data=blogRes.AdminGitHubProject}
// @Router /blog/projects/{id} [put]
func (a *GitHubProjectApi) Update(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	var req blogReq.SaveGitHubProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	req.ID = id
	a.save(c, req, "更新成功")
}

// saveSyncTimeout bounds how long a save waits for its follow-up sync.
const saveSyncTimeout = 30 * time.Second

func (a *GitHubProjectApi) save(c *gin.Context, req blogReq.SaveGitHubProjectReq, message string) {
	result, changed, err := a.service().Save(req)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	if changed {
		// The project is already saved, so its first sync must finish even if
		// the admin closes the page: an aborted request would otherwise leave
		// it unsynced and hidden until the next scheduled run. If a sync of
		// the replaced repository is still running, wait for it rather than
		// skip; the bound covers that fetch and ours (10s timeout each).
		// GitHub failures are recorded on the row; only the bound or a
		// database error lands here, and the saved project still stands.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), saveSyncTimeout)
		defer cancel()
		if synced, syncErr := a.syncer().SyncAfterSave(ctx, result.ID); syncErr == nil {
			result = synced
		}
	}
	commonRes.OkWithDetailed(result, message, c)
}

// Delete
// @Summary 删除开源项目
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "项目ID"
// @Success 200 {object} commonRes.Response
// @Router /blog/projects/{id} [delete]
func (a *GitHubProjectApi) Delete(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	if err := a.service().Delete(id); err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithMessage("删除成功", c)
}

// Sync
// @Summary 立即同步开源项目
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "项目ID"
// @Success 200 {object} commonRes.Response{data=blogRes.AdminGitHubProject}
// @Router /blog/projects/{id}/sync [post]
func (a *GitHubProjectApi) Sync(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	result, err := a.syncer().SyncOne(c.Request.Context(), id)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "同步完成", c)
}

// SyncAll
// @Summary 同步全部开源项目
// @Description 在后台启动同步并立即返回；稍后刷新列表查看各项目同步状态
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} commonRes.Response{data=blogRes.SyncAllResult}
// @Router /blog/projects/sync [post]
func (a *GitHubProjectApi) SyncAll(c *gin.Context) {
	if err := a.syncer().StartSyncAll(); err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(blogRes.SyncAllResult{Started: true}, "已开始同步", c)
}

// ListPublic
// @Summary 获取公开开源项目列表
// @Tags PublicBlog
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param featured query bool false "仅精选"
// @Success 200 {object} commonRes.Response{data=commonRes.PageResult{list=[]blogRes.PublicGitHubProject}}
// @Router /public/projects [get]
func (a *GitHubProjectApi) ListPublic(c *gin.Context) {
	var req blogReq.PublicListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("内容暂不可用", c)
		return
	}
	result, err := a.service().ListPublic(req)
	if err != nil {
		failPublicError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}
