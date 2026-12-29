package integration

import (
	"net/http"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

// SetHubFlows replaces the flow list for a test and returns what undoes it.
func SetHubFlows(flows []hub.Flow) (restore func()) {
	previous := hubFlows
	hubFlows = func() []hub.Flow { return flows }
	return func() { hubFlows = previous }
}

// SetAlertClient replaces the client that reaches Feishu for a test and
// returns what undoes it.
func SetAlertClient(client *http.Client) (restore func()) {
	previous := alertClient
	alertClient = client
	return func() { alertClient = previous }
}
