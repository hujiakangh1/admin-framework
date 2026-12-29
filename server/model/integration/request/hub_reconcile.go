package request

import commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

type ReconcileSettingReq struct {
	Enabled *bool  `json:"enabled" binding:"required"`
	RunAt   string `json:"runAt" binding:"required"` // 06:30, Beijing time
}

type ReconcileItemListReq struct {
	Check  string `json:"check" form:"check"`
	Status string `json:"status" form:"status"` // open or ignored
	Kind   string `json:"kind" form:"kind"`
	BizKey string `json:"bizKey" form:"bizKey"` // beginning of the key
	commonReq.PageInfo
}

type ReconcileActionReq struct {
	Action string `json:"action"` // ignore or restore
	IDs    []uint `json:"ids"`    // 1 to 100 differences
	Reason string `json:"reason"` // required to ignore
}
