package hub

import "time"

type Exec struct {
	BizKey  string
	Version int64
}
type PollRun struct{ Since time.Time }
