package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// Status of a hub task.
const (
	HubStatusPending  = "pending"
	HubStatusRunning  = "running"
	HubStatusSuccess  = "success"
	HubStatusRetrying = "retrying"
	HubStatusManual   = "manual"
	HubStatusIgnored  = "ignored"
)

// HubStatuses lists every task status in display order.
var HubStatuses = []string{HubStatusPending, HubStatusRunning, HubStatusRetrying, HubStatusManual, HubStatusSuccess, HubStatusIgnored}

// Result of one hub task log line.
const (
	HubResultSuccess  = "success"  // one step finished
	HubResultRetry    = "retry"    // failed, will be tried again
	HubResultManual   = "manual"   // handed to a person
	HubResultWaiting  = "waiting"  // something else has to happen first
	HubResultHeld     = "held"     // connection problem, the flow is on hold
	HubResultReleased = "released" // interrupted by a shutdown or a disabled flow
	HubResultRestart  = "restart"  // the source changed during the run
	HubResultOperator = "operator" // manual action
)

// Result of a flow's last poll.
const (
	HubPollSuccess = "success"
	HubPollFailed  = "failed"
)

// Column sizes of hub messages and error codes, in characters.
const (
	HubMessageLimit   = 500
	HubErrorCodeLimit = 80
)

// HubModel is the common part of the hub tables. They have no soft delete: a
// deleted row would still occupy its unique key.
type HubModel struct {
	ID        uint      `gorm:"primarykey" json:"ID"`
	CreatedAt time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// HubKeyHash identifies a row by its exact key. Unique indexes use it because
// MySQL compares text without case by default.
func HubKeyHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
