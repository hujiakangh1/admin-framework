// Package flows lists the integration flows of this deployment. It is apart
// from the hub, which knows nothing about the flows it runs.
package flows

import (
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

// All lists every flow. A new flow is switched off until an operator turns it
// on.
func All() []hub.Flow { return hr.Flows() }
