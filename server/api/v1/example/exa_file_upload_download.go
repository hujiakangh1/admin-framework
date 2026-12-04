package example

import (
	"errors"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example/request"
	exampleRes "github.com/flipped-aurora/gin-vue-admin/server/model/example/response"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"strconv"
)

const schemaOutdatedMessage = "附件数据表结构未升级，请联系管理员执行数据库迁移"

// schemaOutdated reports whether the attachment tables lack columns the current
// models need. It runs only on the failure path, and logs what is missing.
func schemaOutdated() bool {
	missing, err := fileService.MissingManagedFileSchema(global.GVA_DB)
	if err != nil || len(missing) == 0 {
		return false
	}
	global.GVA_LOG.Error("附件数据表结构未升级，缺少以下表或字段", zap.Strings("missing", missing))
	return true
}

func uploadFailureMessage(err error) string {
	switch {
	case errors.Is(err, fileService.ErrAttachmentRegistry) && schemaOutdated():
		return schemaOutdatedMessage
	case errors.Is(err, fileService.ErrAttachmentRegistry):
		return "附件登记失败，请稍后重试或联系管理员检查数据库"
	case errors.Is(err, fileService.ErrAttachmentStorage):
		return "附件存储失败，请检查存储配置或稍后重试"
	default:
		return "上传失败，请稍后重试"
	}
}

type FileUploadAndDownloadApi struct{}

// UploadFile
// @Tags      ExaFileUploadAndDownload
// @Summary   上传文件示例
// @Security  ApiKeyAuth
// @accept    multipart/form-data
// @Produce   application/json
// @Param     file  formData  file                                                           true  "上传文件示例"
// @Param     scene formData string false "image、richtext 或 attachment"
// @Param     visibility formData string false "public 或 private；普通附件默认 private"
// @Param     temporary formData bool false "是否为临时文件"
// @Param     classId formData int false "附件分类ID"
// @Success   200   {object}  response.Response{data=exampleRes.ExaFileResponse,msg=string}  "上传文件示例,返回包括文件详情"
// @Router    /fileUploadAndDownload/upload [post]
func (b *FileUploadAndDownloadApi) UploadFile(c *gin.Context) {
	var maximum int64
	for _, policy := range upload.Policies() {
		if policy.MaxSize > maximum {
			maximum = policy.MaxSize
		}
	}
	if !LimitUploadBody(c, maximum+(1<<20)) {
		return
	}
	if err := c.Request.ParseMultipartForm(2 << 20); err != nil {
		if c.Request.MultipartForm != nil {
			defer c.Request.MultipartForm.RemoveAll()
		}
		uploadBodyError(c, err)
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	headers := c.Request.MultipartForm.File["file"]
	if len(headers) != 1 || len(c.Request.MultipartForm.File) != 1 {
		response.FailWithMessage("每次请求只能上传一个文件", c)
		return
	}
	ownerID := utils.GetUserID(c)
	if ownerID == 0 {
		response.NoAuth("请先登录", c)
		return
	}
	scene := c.DefaultPostForm("scene", "image")
	visibility := c.PostForm("visibility")
	if visibility != "" && visibility != "public" && visibility != "private" {
		response.FailWithMessage("无效的附件访问类型", c)
		return
	}
	temporary := c.Query("noSave") == "1"
	if value := c.PostForm("temporary"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			response.FailWithMessage("临时附件参数无效", c)
			return
		}
		temporary = parsed
	}
	classID, err := strconv.Atoi(c.DefaultPostForm("classId", "0"))
	if err != nil || classID < 0 {
		response.FailWithMessage("附件分类参数无效", c)
		return
	}
	if _, err := upload.Validate(headers[0], scene); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	file, err := fileUploadAndDownloadService.UploadManagedFile(headers[0], fileService.UploadOptions{OwnerID: ownerID, Scene: scene, Visibility: visibility, Temporary: temporary, ClassID: classID})
	if err != nil {
		global.GVA_LOG.Error("上传文件失败!", zap.Error(err))
		response.FailWithMessage(uploadFailureMessage(err), c)
		return
	}
	response.OkWithDetailed(exampleRes.ExaFileResponse{File: file}, "上传成功", c)
}

// EditFileName 编辑文件名或者备注
func (b *FileUploadAndDownloadApi) EditFileName(c *gin.Context) {
	var file example.ExaFileUploadAndDownload
	err := c.ShouldBindJSON(&file)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	err = fileUploadAndDownloadService.EditFileNameForUser(file, utils.GetUserID(c))
	if err != nil {
		global.GVA_LOG.Error("编辑失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("编辑成功", c)
}

// DeleteFile
// @Tags      ExaFileUploadAndDownload
// @Summary   删除文件
// @Security  ApiKeyAuth
// @Produce   application/json
// @Param     data  body      example.ExaFileUploadAndDownload  true  "传入文件里面id即可"
// @Success   200   {object}  response.Response{msg=string}     "删除文件"
// @Router    /fileUploadAndDownload/deleteFile [post]
func (b *FileUploadAndDownloadApi) DeleteFile(c *gin.Context) {
	var file example.ExaFileUploadAndDownload
	err := c.ShouldBindJSON(&file)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := fileUploadAndDownloadService.DeleteFileForUser(file.ID, utils.GetUserID(c)); err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// GetFileList
// @Tags      ExaFileUploadAndDownload
// @Summary   分页文件列表
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      request.ExaAttachmentCategorySearch                                        true  "页码, 每页大小, 分类id"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "分页文件列表,返回包括列表,总数,页码,每页数量"
// @Router    /fileUploadAndDownload/getFileList [post]
func (b *FileUploadAndDownloadApi) GetFileList(c *gin.Context) {
	var pageInfo request.ExaAttachmentCategorySearch
	err := c.ShouldBindJSON(&pageInfo)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	list, total, err := fileUploadAndDownloadService.GetFileRecordInfoListForUser(pageInfo, utils.GetUserID(c))
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		if schemaOutdated() {
			response.FailWithMessage(schemaOutdatedMessage, c)
			return
		}
		response.FailWithMessage("获取失败", c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
}

// ImportURL
// @Tags      ExaFileUploadAndDownload
// @Summary   导入URL
// @Security  ApiKeyAuth
// @Produce   application/json
// @Param     data  body      example.ExaFileUploadAndDownload  true  "对象"
// @Success   200   {object}  response.Response{msg=string}     "导入URL"
// @Router    /fileUploadAndDownload/importURL [post]
func (b *FileUploadAndDownloadApi) ImportURL(c *gin.Context) {
	var file []example.ExaFileUploadAndDownload
	err := c.ShouldBindJSON(&file)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	if err := fileUploadAndDownloadService.ImportURL(&file); err != nil {
		global.GVA_LOG.Error("导入URL失败!", zap.Error(err))
		response.FailWithMessage("导入URL失败", c)
		return
	}
	response.OkWithMessage("导入URL成功", c)
}
