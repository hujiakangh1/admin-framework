package integration

import "github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"

// SetHubFlows replaces the flow list for a test and returns what undoes it.
func SetHubFlows(flows []hub.Flow) (restore func()) {
	previous := hubFlows
	hubFlows = func() []hub.Flow { return flows }
	return func() { hubFlows = previous }
}
