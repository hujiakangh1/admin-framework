package example

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"github.com/gin-gonic/gin"
)

// LimitUploadBody must run before any form accessor parses the request body.
func LimitUploadBody(c *gin.Context, maxBytes int64) bool {
	if c.Request.ContentLength > maxBytes {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, response.Response{Code: response.ERROR, Msg: "上传内容超过允许大小"})
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	return true
}

func uploadBodyError(c *gin.Context, err error) {
	var maxError *http.MaxBytesError
	if errors.As(err, &maxError) {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, response.Response{Code: response.ERROR, Msg: "上传内容超过允许大小"})
		return
	}
	c.AbortWithStatusJSON(http.StatusBadRequest, response.Response{Code: response.ERROR, Msg: "文件格式错误或接收不完整"})
}

// UploadPolicy returns the same scene rules used by the server.
// @Tags ExaFileUploadAndDownload
// @Summary 获取附件上传策略
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} response.Response
// @Router /fileUploadAndDownload/policy [get]
func (b *FileUploadAndDownloadApi) UploadPolicy(c *gin.Context) {
	response.OkWithData(gin.H{"policies": upload.Policies()}, c)
}

// DownloadManagedFile streams a file only after record-level authorization.
// @Tags ExaFileUploadAndDownload
// @Summary 下载受控附件
// @Security ApiKeyAuth
// @Param id path int true "文件ID"
// @Param thumbnail query bool false "下载缩略图"
// @Produce application/octet-stream
// @Success 200 {file} binary
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Router /fileUploadAndDownload/download/{id} [get]
func (b *FileUploadAndDownloadApi) DownloadManagedFile(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	thumbnail := c.Query("thumbnail") == "1" || c.Query("thumbnail") == "true"
	path, file, err := fileUploadAndDownloadService.DownloadFile(uint(id), utils.GetUserID(c), thumbnail)
	if err != nil {
		status := http.StatusNotFound
		// Avoid revealing whether a private identifier exists.
		c.AbortWithStatusJSON(status, response.Response{Code: response.ERROR, Msg: "附件不存在或无权访问"})
		return
	}
	f, err := os.Open(path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	if !thumbnail && file.Mime != "" {
		c.Header("Content-Type", file.Mime)
	}
	http.ServeContent(c.Writer, c.Request, file.Name, stat.ModTime(), f)
}

type attachmentIDsRequest struct {
	FileIDs []uint `json:"fileIds" binding:"required,min=1,max=100,dive,gt=0"`
}

// CommitManagedFiles retains the authenticated owner's temporary uploads.
// @Tags ExaFileUploadAndDownload
// @Summary 保留临时附件
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body attachmentIDsRequest true "文件ID列表"
// @Success 200 {object} response.Response
// @Router /fileUploadAndDownload/commit [post]
func (b *FileUploadAndDownloadApi) CommitManagedFiles(c *gin.Context) {
	var req attachmentIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请选择有效的附件", c)
		return
	}
	if err := fileUploadAndDownloadService.CommitFiles(req.FileIDs, utils.GetUserID(c)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("附件已保留", c)
}

// ReleaseManagedFiles releases only unreferenced temporary uploads.
// @Tags ExaFileUploadAndDownload
// @Summary 释放临时附件
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body attachmentIDsRequest true "文件ID列表"
// @Success 200 {object} response.Response
// @Router /fileUploadAndDownload/release [post]
func (b *FileUploadAndDownloadApi) ReleaseManagedFiles(c *gin.Context) {
	var req attachmentIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请选择有效的附件", c)
		return
	}
	if err := fileUploadAndDownloadService.ReleaseFiles(req.FileIDs, utils.GetUserID(c)); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("临时附件已释放", c)
}
