package analysis

import (
	"context"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
)

const (
	keepFor     = 10 * time.Minute // Kingdee data
	loadTimeout = 60 * time.Second
)

// origin is what the data depend on: other settings, or another day, need
// other data.
type origin struct {
	source, baseDate, fields string
	connection               uint
	today                    model.Date
}

// state is what the requests share: the last data and who is asking.
type state struct {
	loading sync.Mutex // one load at a time, the others wait for its result

	mu     sync.Mutex
	view   *shortage.View
	origin origin
	asking map[uint]bool
}

var shared = &state{}

func (s *Service) origin() origin {
	c := s.config
	return origin{source: sourceName(c), baseDate: c.BaseDate, fields: c.KingdeeFields, connection: c.KingdeeConfigID, today: model.DateOf(s.now())}
}

func sourceName(c config.Shortage) string {
	if c.Source == "" {
		return "mock"
	}
	return c.Source
}

// view returns the data that all queries of one request use.
func (s *Service) view(ctx context.Context, refresh bool) (*shortage.View, error) {
	wanted := s.origin()
	if !refresh {
		if view := s.state.fresh(wanted, s.now()); view != nil {
			return view, nil
		}
	}
	s.state.loading.Lock()
	defer s.state.loading.Unlock()
	if !refresh {
		if view := s.state.fresh(wanted, s.now()); view != nil {
			return view, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	from, err := s.open(s.config, s.db)
	if err != nil {
		return nil, shortage.Invalid("缺料分析的数据来源不可用：" + err.Error())
	}
	snapshot, err := from.Load(ctx)
	if err != nil {
		return nil, shortage.Invalid("取数失败：" + err.Error())
	}
	view := shortage.NewView(snapshot, wanted.source, s.now())
	s.state.mu.Lock()
	defer s.state.mu.Unlock()
	s.state.view, s.state.origin = view, wanted
	return view, nil
}

func (s *state) fresh(wanted origin, now time.Time) *shortage.View {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.view == nil || s.origin != wanted || wanted.source != "mock" && now.Sub(s.view.LoadedAt) >= keepFor {
		return nil
	}
	return s.view
}

// begin lets a user ask one question at a time.
func (s *state) begin(user uint) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asking[user] {
		return false
	}
	if s.asking == nil {
		s.asking = map[uint]bool{}
	}
	s.asking[user] = true
	return true
}

func (s *state) end(user uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.asking, user)
}
