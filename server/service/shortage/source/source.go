// Package source reads the data of the shortage analysis, from built-in mock
// data or from Kingdee. Both only read.
package source

import (
	"context"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// Source returns all data of one calculation, or an error when any part of it
// is missing. The caller owns the result.
type Source interface {
	Load(ctx context.Context) (*shortage.Snapshot, error)
}
