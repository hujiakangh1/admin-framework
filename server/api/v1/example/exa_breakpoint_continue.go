package example

import (
	"net/http"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	exampleRes "github.com/flipped-aurora/gin-vue-admin/server/model/example/response"
	service "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

// BreakpointContinue receives one bounded, checksum-verified owner-scoped chunk.
// @Tags ExaFileUploadAndDownload
// @Summary 上传断点续传分片
// @Security ApiKeyAuth
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "分片文件"
// @Success 200 {object} response.Response{data=exampleRes.FileResponse}
// @Router /fileUploadAndDownload/breakpointContinue [post]
func (b *FileUploadAndDownloadApi) BreakpointContinue(c *gin.Context) {
	if !LimitUploadBody(c, utils.DefaultChunkMaxSize+(1<<20)) {
		return
	}
	if err := c.Request.ParseMultipartForm(64 << 10); err != nil {
		uploadBodyError(c, err)
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	owner := utils.GetUserID(c)
	if owner == 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	chunkNumber, numberErr := strconv.Atoi(c.PostForm("chunkNumber"))
	chunkTotal, totalErr := strconv.Atoi(c.PostForm("chunkTotal"))
	if numberErr != nil || totalErr != nil {
		response.FailWithMessage("分片序号和数量必须为整数", c)
		return
	}
	files := c.Request.MultipartForm.File["file"]
	if len(files) != 1 {
		response.FailWithMessage("请选择一个分片文件", c)
		return
	}
	if files[0].Size > utils.DefaultChunkMaxSize {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, response.Response{Code: response.ERROR, Msg: "分片大小超过限制"})
		return
	}
	file, err := fileUploadAndDownloadService.ReceiveFileChunk(owner, service.ChunkUploadRequest{
		FileMd5: c.PostForm("fileMd5"), FileName: c.PostForm("fileName"), ChunkMd5: c.PostForm("chunkMd5"),
		ChunkNumber: chunkNumber, ChunkTotal: chunkTotal, SessionID: c.PostForm("sessionId"), Scene: c.PostForm("scene"),
	}, files[0])
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(exampleRes.FileResponse{File: file}, "分片创建成功", c)
}

// FindFile creates or resumes an authenticated user's upload session.
// @Tags ExaFileUploadAndDownload
// @Summary 查找断点续传会话
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} response.Response{data=exampleRes.FileResponse}
// @Router /fileUploadAndDownload/findFile [get]
func (b *FileUploadAndDownloadApi) FindFile(c *gin.Context) {
	owner := utils.GetUserID(c)
	if owner == 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	total, err := strconv.Atoi(c.Query("chunkTotal"))
	if err != nil {
		response.FailWithMessage("分片数量必须为整数", c)
		return
	}
	file, err := fileUploadAndDownloadService.FindOrCreateFile(owner, c.Query("fileMd5"), c.Query("fileName"), total, c.Query("sessionId"), c.Query("scene"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(exampleRes.FileResponse{File: file}, "查找成功", c)
}

// BreakpointContinueFinish streams a complete upload through managed validation.
// @Tags ExaFileUploadAndDownload
// @Summary 完成断点续传并登记附件
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} response.Response{data=exampleRes.FilePathResponse}
// @Router /fileUploadAndDownload/breakpointContinueFinish [post]
func (b *FileUploadAndDownloadApi) BreakpointContinueFinish(c *gin.Context) {
	owner := utils.GetUserID(c)
	if owner == 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	file, err := fileUploadAndDownloadService.FinishChunkUpload(owner, c.Query("fileMd5"), c.Query("fileName"), c.Query("sessionId"))
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(exampleRes.FilePathResponse{FilePath: file.Url, File: file}, "文件创建成功", c)
}

// RemoveChunk only removes the authenticated owner's session chunks.
// @Tags ExaFileUploadAndDownload
// @Summary 删除断点续传分片
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Success 200 {object} response.Response
// @Router /fileUploadAndDownload/removeChunk [post]
func (b *FileUploadAndDownloadApi) RemoveChunk(c *gin.Context) {
	owner := utils.GetUserID(c)
	if owner == 0 {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if !LimitUploadBody(c, 64<<10) {
		return
	}
	var req struct {
		FileMd5   string `json:"fileMd5"`
		FileName  string `json:"fileName"`
		SessionID string `json:"sessionId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("会话参数无效", c)
		return
	}
	if err := fileUploadAndDownloadService.DeleteFileChunk(owner, req.FileMd5, req.FileName, req.SessionID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("缓存分片删除成功", c)
}
