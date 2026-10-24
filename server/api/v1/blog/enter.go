package blog

import (
	"errors"

	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ApiGroup struct {
	ArticleApi
	CaseStudyApi
	SiteProfileApi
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
