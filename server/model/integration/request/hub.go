package request

import commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

// HubFlowReq needs Enabled spelled out, so that a request without it cannot
// turn a flow off. WasEnabled is the switch as the page showed it.
type HubFlowReq struct {
	Flow            string `json:"flow" binding:"required"`
	Enabled         *bool  `json:"enabled" binding:"required"`
	IntervalMinutes int    `json:"intervalMinutes"`
	WasEnabled      *bool  `json:"wasEnabled" binding:"required"`
}

type HubRunReq struct {
	Flow string `json:"flow" binding:"required"`
}

// HubApproveReq repeats the number the page showed, so that nobody approves
// more than they have seen.
type HubApproveReq struct {
	Flow  string `json:"flow" binding:"required"`
	Count int    `json:"count" binding:"required,min=1"`
}

type HubTaskListReq struct {
	Flow      string `json:"flow" form:"flow"`
	Status    string `json:"status" form:"status"`
	BizKey    string `json:"bizKey" form:"bizKey"` // beginning of the key
	ErrorCode string `json:"errorCode" form:"errorCode"`
	commonReq.PageInfo
}

type HubActionReq struct {
	Action string `json:"action"` // retry, restart or ignore
	IDs    []uint `json:"ids"`    // 1 to 100 tasks
	Reason string `json:"reason"` // required to ignore
}
