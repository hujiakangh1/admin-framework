package request

// HubAlertReq needs Enabled spelled out, so that a request without it cannot
// turn the alerts off. An empty Webhook keeps the saved one.
type HubAlertReq struct {
	Enabled *bool  `json:"enabled" binding:"required"`
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
	PageURL string `json:"pageUrl"`
}
