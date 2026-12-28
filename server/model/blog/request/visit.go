package request

import commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

// RecordVisitReq is sent by the public site each time a page is opened.
type RecordVisitReq struct {
	VisitorID string `json:"visitorId"` // 浏览器随机编号（UUID）
	Path      string `json:"path"`      // 公开页面路径，如 /articles/bos-plugin
	Referrer  string `json:"referrer"`  // 来源网站域名，可为空
	Ref       string `json:"ref"`       // 专属链接代码，可为空
}

type VisitListReq struct {
	LinkID uint `json:"linkId" form:"linkId"` // 只看某个专属链接带来的访问
	commonReq.PageInfo
}

type SaveVisitorLinkReq struct {
	ID   uint   `json:"id" swaggerignore:"true"`
	Name string `json:"name"` // 1–50 字，如“XX公司-简历”
}
