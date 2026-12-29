// Package flows lists the integration flows of this deployment. It is apart
// from the hub, which knows nothing about the flows it runs.
package flows

import (
	"slices"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/approval"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
)

// All lists every flow. A new flow is switched off until an operator turns it
// on.
func All() []hub.Flow { return slices.Concat(hr.Flows(), approval.Flows()) }

// Checks lists what is compared every day, in the order of the page.
func Checks() []reconcile.Check {
	return slices.Concat(approval.Checks(), hr.Checks(), []reconcile.Check{reconcile.OrderCheck()})
}
