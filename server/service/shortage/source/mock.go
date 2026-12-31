package source

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

//go:embed mock-data.json
var mockData []byte

// Mock serves the built-in data, moved to its base date.
type Mock struct {
	base shortage.Date
	now  func() time.Time
}

// NewMock uses today as the base date when base is zero.
func NewMock(base shortage.Date, now func() time.Time) *Mock {
	return &Mock{base: base, now: now}
}

func (m *Mock) Load(context.Context) (*shortage.Snapshot, error) {
	s := new(shortage.Snapshot)
	if err := json.Unmarshal(mockData, s); err != nil {
		return nil, fmt.Errorf("模拟数据不正确：%w", err)
	}
	base := m.base
	if base == 0 {
		base = shortage.DateOf(m.now())
	}
	move(s, int(base-s.BaseDate))
	return s, s.Validate()
}

func move(s *shortage.Snapshot, days int) {
	add := func(dates ...*shortage.Date) {
		for _, date := range dates {
			if *date != 0 {
				*date = date.AddDays(days)
			}
		}
	}
	add(&s.BaseDate)
	for i := range s.BOM {
		add(&s.BOM[i].Effective)
	}
	for i := range s.Orders {
		add(&s.Orders[i].Start, &s.Orders[i].Finish)
	}
	for i := range s.Requirements {
		add(&s.Requirements[i].NeedDate)
	}
	for i := range s.Purchases {
		add(&s.Purchases[i].Ordered, &s.Purchases[i].Expected)
	}
	for i := range s.Plans {
		add(&s.Plans[i].Suggested)
	}
	for i := range s.Changes {
		add(&s.Changes[i].Effective)
	}
	for i := range s.Receipts {
		add(&s.Receipts[i].Ordered, &s.Receipts[i].Received)
	}
}
