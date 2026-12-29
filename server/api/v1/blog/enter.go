package blog

import (
	"errors"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type ApiGroup struct {
	ArticleApi
	CaseStudyApi
	SiteProfileApi
	GitHubProjectApi
	PageApi
	VisitApi
}

func failPublicNotFound(c *gin.Context) {
	commonRes.FailWithDetailed(gin.H{}, "内容不存在", c)
}

func failPublicError(err error, c *gin.Context) {
	if errors.Is(err, blogService.ErrPublicContentNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
		failPublicNotFound(c)
		return
	}
	commonRes.FailWithMessage("内容暂不可用", c)
}

func failInvalidRequest(c *gin.Context) {
	commonRes.FailWithMessage("请求参数无效", c)
}

func failPrivateError(err error, c *gin.Context) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		commonRes.FailWithMessage("内容不存在", c)
		return
	}
	message := err.Error()
	if blogService.IsValidationError(err) {
		commonRes.FailWithMessage(message, c)
		return
	}
	for _, trusted := range []string{
		"slug 必须为 2-120 位小写 kebab-case",
		"slug 已被文章或案例使用",
		"已发布内容不能修改 slug",
		"联系渠道类型或内容无效",
		"技术栈必须是字符串数组",
	} {
		if message == trusted {
			commonRes.FailWithMessage(message, c)
			return
		}
	}
	if strings.HasPrefix(message, "发布文章缺少：") || strings.HasPrefix(message, "发布案例缺少：") {
		commonRes.FailWithMessage(message, c)
		return
	}
	global.GVA_LOG.Error("Blog 私有接口处理失败", zap.Error(err))
	if blogSchemaOutdated() {
		commonRes.FailWithMessage(blogSchemaOutdatedMessage, c)
		return
	}
	commonRes.FailWithMessage("操作失败", c)
}

const blogSchemaOutdatedMessage = "博客数据表结构未升级，请联系管理员执行数据库迁移"

// blogSchemaOutdated reports whether the blog tables lack columns the current
// models need. It runs only on the failure path, and logs what is missing.
func blogSchemaOutdated() bool {
	missing, err := blogService.MissingBlogSchema(global.GVA_DB)
	if err != nil || len(missing) == 0 {
		return false
	}
	global.GVA_LOG.Error("博客数据表结构未升级，缺少以下表或字段", zap.Strings("missing", missing))
	return true
}
