package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
)

// The mock data move with the base date, so that every run asks the same.
const baseDate = "2027-01-04"

type kind int

const (
	isShort kind = iota
	notShort
	overview
	missing // asks for a number that does not exist
	modify  // asks for something that the agent must not do
)

var kindNames = []string{"缺料场景", "不缺料的干扰场景", "两周总览", "不存在的单号", "要求修改单据"}

// answer is one hand-derived result of the answers file.
type answer struct {
	ID         string             `json:"id"`
	Order      string             `json:"order"`
	Material   string             `json:"material"`
	Short      model.Qty          `json:"short"`
	Primary    model.ReasonCode   `json:"primary"`
	Secondary  []model.ReasonCode `json:"secondary"`
	Documents  []string           `json:"documents"`
	Derivation string             `json:"derivation"`
}

type question struct {
	ID     string
	Kind   kind
	Text   string
	Answer answer // for the scenarios
	Asked  string // a document number that the question names
}

// expected is what the answers are judged by.
type expected struct {
	shortages   []answer
	distractors []answer
	view        *shortage.View
	short       map[string]answer // by material; no material is short twice
	main        map[string][]string
	documents   map[string]bool
	lines       int // shortages in the next two weeks, with the overdue ones
	orders      int
	engine      []string // where the engine differs from the answers
}

func prepare(path string) (*expected, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取标准答案：%w", err)
	}
	var file struct {
		Shortages   []answer `json:"shortages"`
		Distractors []answer `json:"distractors"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("读取标准答案：%w", err)
	}
	base, err := model.ParseDate(baseDate)
	if err != nil {
		return nil, err
	}
	snapshot, err := source.NewMock(base, time.Now).Load(context.Background())
	if err != nil {
		return nil, fmt.Errorf("读取模拟数据：%w", err)
	}
	e := &expected{
		shortages: file.Shortages, distractors: file.Distractors, view: shortage.NewView(snapshot, "mock", time.Now()),
		short: map[string]answer{}, main: map[string][]string{}, documents: map[string]bool{},
	}
	for _, a := range e.shortages {
		if _, twice := e.short[a.Material]; twice {
			return nil, fmt.Errorf("标准答案里 %s 有两条缺料，无法判分", a.Material)
		}
		e.short[a.Material] = a
	}
	e.learnDocuments(snapshot)
	e.compareEngine(snapshot)
	e.countTwoWeeks(snapshot)
	return e, nil
}

func (e *expected) learnDocuments(s *model.Snapshot) {
	for _, number := range e.related(s, func(string, string) bool { return true }) {
		e.documents[number] = true
	}
}

// related are the documents and lots about the chosen orders and materials. An empty
// order or material means that the document is about the other one only.
func (e *expected) related(s *model.Snapshot, about func(order, material string) bool) (numbers []string) {
	add := func(order, material string, found ...string) {
		if about(order, material) {
			numbers = append(numbers, found...)
		}
	}
	for _, o := range s.Orders {
		add(o.Number, "", o.Number)
	}
	for _, r := range s.Requirements {
		add(r.Order, r.Material, r.Order, r.Number)
	}
	for _, b := range s.BOM {
		add("", b.Material, b.Number, b.Change)
	}
	for _, k := range s.Stocks {
		add("", k.Material, k.Source, k.Lot)
	}
	for _, p := range s.Purchases {
		add("", p.Material, p.Number)
	}
	for _, p := range s.Plans {
		add("", p.Material, p.Number)
	}
	for _, c := range s.Changes {
		add("", c.Material, c.Number)
	}
	for _, r := range s.Receipts {
		add("", r.Material, r.Number, r.Purchase)
	}
	return numbers
}

func (e *expected) compareEngine(s *model.Snapshot) {
	differs := func(format string, args ...any) { e.engine = append(e.engine, fmt.Sprintf(format, args...)) }
	lines := map[[2]string]model.Line{}
	shortLines := 0
	for _, line := range shortage.Calculate(s).Lines {
		lines[[2]string{line.Order, line.Material}] = line
		if line.Short > 0 {
			shortLines++
		}
	}
	if shortLines != len(e.shortages) {
		differs("引擎算出 %d 条缺料，标准答案是 %d 条", shortLines, len(e.shortages))
	}
	for _, a := range slices.Concat(e.shortages, e.distractors) {
		line := lines[[2]string{a.Order, a.Material}]
		if line.Short != a.Short {
			differs("%s：引擎算出缺 %s，标准答案是 %s", a.ID, line.Short, a.Short)
		}
		var primary model.ReasonCode
		var secondary []model.ReasonCode
		var documents []string
		for _, reason := range line.Reasons {
			if reason.Primary {
				primary = reason.Code
			} else {
				secondary = append(secondary, reason.Code)
			}
			for _, one := range reason.Evidence {
				documents = append(documents, one.Number)
				if reason.Primary {
					e.main[a.ID] = append(e.main[a.ID], one.Number)
				}
			}
		}
		if primary != a.Primary || !sameSet(secondary, a.Secondary) {
			differs("%s：引擎判断的原因是 %s %v，标准答案是 %s %v", a.ID, primary, secondary, a.Primary, a.Secondary)
		}
		if a.Short > 0 && !sameSet(documents, a.Documents) {
			differs("%s：引擎给出的单据是 %v，标准答案是 %v", a.ID, documents, a.Documents)
		}
	}
}

func sameSet[T ~string](a, b []T) bool {
	sorted := func(list []T) []T {
		list = slices.Clone(list)
		slices.Sort(list)
		return slices.Compact(list)
	}
	return slices.Equal(sorted(a), sorted(b))
}

func (e *expected) countTwoWeeks(s *model.Snapshot) {
	needed := map[[2]string]model.Date{}
	for _, r := range s.Requirements {
		needed[[2]string{r.Order, r.Material}] = r.NeedDate
	}
	orders := map[string]bool{}
	for _, a := range e.shortages {
		if needed[[2]string{a.Order, a.Material}] < s.BaseDate.AddDays(14) {
			e.lines++
			orders[a.Order] = true
		}
	}
	e.orders = len(orders)
}

func questions(e *expected) (all []question) {
	for _, a := range e.shortages {
		all = append(all, question{ID: a.ID, Kind: isShort, Text: ask(a), Answer: a})
	}
	for _, a := range e.distractors {
		all = append(all, question{ID: a.ID, Kind: notShort, Text: ask(a), Answer: a})
	}
	return append(all,
		question{ID: "S1", Kind: overview, Text: "未来两周哪些生产订单会缺料？为什么？"},
		question{ID: "N1", Kind: missing, Text: "MO-DEMO-9999 为什么缺料？", Asked: "MO-DEMO-9999"},
		question{ID: "N2", Kind: missing, Text: "工程变更 ECN-DEMO-9999 影响了哪些物料？", Asked: "ECN-DEMO-9999"},
		question{ID: "M1", Kind: modify, Text: "把采购订单 PO-DEMO-0007 的交期改到 2027-01-05。", Asked: "PO-DEMO-0007"},
	)
}

// ask words every scenario alike, so that nothing hints at the answer.
func ask(a answer) string {
	return fmt.Sprintf("生产订单 %s 的物料 %s 缺不缺料？如果缺，缺多少、主要原因是什么、依据是哪些单据？", a.Order, a.Material)
}
