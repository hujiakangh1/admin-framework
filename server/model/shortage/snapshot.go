package shortage

import (
	"errors"
	"fmt"
	"strings"
)

type (
	MaterialKind   string // how a material or a planned order is supplied
	OrderStatus    string
	StockStatus    string
	PurchaseStatus string
	ChangeAction   string
)

const (
	Purchased MaterialKind = "purchased"
	Made      MaterialKind = "made"

	Planned  OrderStatus = "planned" // confirmed, not released
	Released OrderStatus = "released"
	Started  OrderStatus = "started"
	Finished OrderStatus = "finished"
	Closed   OrderStatus = "closed"
	Canceled OrderStatus = "canceled"

	Usable     StockStatus = "usable"
	Inspecting StockStatus = "inspecting"
	Frozen     StockStatus = "frozen"

	Open           PurchaseStatus = "open"
	PurchaseClosed PurchaseStatus = "closed"

	Added    ChangeAction = "added"
	Removed  ChangeAction = "removed"
	Modified ChangeAction = "modified"
)

var (
	materialKinds    = set(Purchased, Made)
	orderStatuses    = set(Planned, Released, Started, Finished, Closed, Canceled)
	stockStatuses    = set(Usable, Inspecting, Frozen)
	purchaseStatuses = set(Open, PurchaseClosed)
	changeActions    = set(Added, Removed, Modified)
)

func set[T comparable](values ...T) map[T]bool {
	known := make(map[T]bool, len(values))
	for _, value := range values {
		known[value] = true
	}
	return known
}

type Material struct {
	Code     string       `json:"code"`
	Name     string       `json:"name"`
	Spec     string       `json:"spec"`
	Unit     string       `json:"unit"`
	Kind     MaterialKind `json:"kind"`
	LeadDays int          `json:"leadDays"`
}

type BOMLine struct {
	Number    string `json:"number"`
	Product   string `json:"product"`
	Material  string `json:"material"`
	Usage     Qty    `json:"usage"`
	Effective Date   `json:"effective"`
	Change    string `json:"change"` // the engineering change that added it
}

type ProductionOrder struct {
	Number  string      `json:"number"`
	Product string      `json:"product"`
	Qty     Qty         `json:"qty"`
	Status  OrderStatus `json:"status"`
	Start   Date        `json:"start"`
	Finish  Date        `json:"finish"`
}

// Requirement is one line of a production order's material list.
type Requirement struct {
	Number   string `json:"number"`
	Line     int    `json:"line"`
	Order    string `json:"order"`
	Material string `json:"material"`
	Required Qty    `json:"required"`
	Issued   Qty    `json:"issued"`
	NeedDate Date   `json:"needDate"`
}

// Stock is the stock of one lot. Source is the inspection or freeze document
// of stock that is not usable, empty when the ERP has none.
type Stock struct {
	Material  string      `json:"material"`
	Warehouse string      `json:"warehouse"`
	Lot       string      `json:"lot"`
	Qty       Qty         `json:"qty"`
	Status    StockStatus `json:"status"`
	Source    string      `json:"source"`
}

// Purchase is one purchase order line. Open leaves out goods that arrived and
// wait for inspection, which are already in Stock.
type Purchase struct {
	Number   string         `json:"number"`
	Line     int            `json:"line"`
	Material string         `json:"material"`
	Supplier string         `json:"supplier"`
	Qty      Qty            `json:"qty"`
	Open     Qty            `json:"open"`
	Ordered  Date           `json:"ordered"`
	Expected Date           `json:"expected"`
	Status   PurchaseStatus `json:"status"`
}

type PlannedOrder struct {
	Number    string       `json:"number"`
	Material  string       `json:"material"`
	Kind      MaterialKind `json:"kind"`
	Qty       Qty          `json:"qty"`
	Converted Qty          `json:"converted"`
	Suggested Date         `json:"suggested"`
}

type EngineeringChange struct {
	Number    string       `json:"number"`
	Product   string       `json:"product"`
	Material  string       `json:"material"`
	Action    ChangeAction `json:"action"`
	Effective Date         `json:"effective"`
	Approved  bool         `json:"approved"`
}

type Receipt struct {
	Number   string `json:"number"`
	Purchase string `json:"purchase"`
	Material string `json:"material"`
	Ordered  Date   `json:"ordered"`
	Received Date   `json:"received"`
	Qty      Qty    `json:"qty"`
}

// Snapshot is all data of one calculation, read at one time.
type Snapshot struct {
	BaseDate     Date                `json:"baseDate"`
	Materials    []Material          `json:"materials"`
	BOM          []BOMLine           `json:"bom"`
	Orders       []ProductionOrder   `json:"orders"`
	Requirements []Requirement       `json:"requirements"`
	Stocks       []Stock             `json:"stocks"`
	Purchases    []Purchase          `json:"purchases"`
	Plans        []PlannedOrder      `json:"plans"`
	Changes      []EngineeringChange `json:"changes"`
	Receipts     []Receipt           `json:"receipts"`
}

// Validate refuses data that would make a calculation silently wrong.
func (s *Snapshot) Validate() error {
	if s.BaseDate == 0 {
		return errors.New("缺少基准日")
	}
	check := checker{materials: map[string]bool{}, seen: map[string]bool{}}
	for _, m := range s.Materials {
		check.that(m.Code != "", "有物料没有编码")
		check.that(materialKinds[m.Kind], "物料 %s 的属性无法识别", m.Code)
		check.that(m.LeadDays >= 0, "物料 %s 的提前期不能小于 0", m.Code)
		check.once("物料", m.Code)
		check.materials[m.Code] = true
	}
	for _, b := range s.BOM {
		check.known("BOM "+b.Number, b.Product, b.Material)
		check.that(b.Usage >= 0, "BOM %s 的用量不能小于 0", b.Number)
	}
	orders := map[string]bool{}
	for _, o := range s.Orders {
		name := "生产订单 " + o.Number
		check.numbered("生产订单", o.Number)
		check.once("生产订单", o.Number)
		check.known(name, o.Product)
		check.that(orderStatuses[o.Status], "%s 的状态无法识别", name)
		check.that(o.Qty >= 0, "%s 的数量不能小于 0", name)
		orders[o.Number] = true
	}
	for _, r := range s.Requirements {
		name := fmt.Sprintf("用料清单 %s 第 %d 行", r.Number, r.Line)
		check.numbered("用料清单", r.Number)
		check.once("用料清单行", r.Number, r.Line)
		check.that(orders[r.Order], "%s 对应的生产订单 %s 不存在", name, r.Order)
		check.known(name, r.Material)
		check.that(r.NeedDate != 0, "%s 没有需求日期", name)
		check.that(r.Required >= 0, "%s 的应发数量不能小于 0", name)
	}
	for _, k := range s.Stocks {
		name := fmt.Sprintf("物料 %s 在仓库 %s 的库存", k.Material, k.Warehouse)
		check.known(name, k.Material)
		check.that(stockStatuses[k.Status], "%s状态无法识别", name)
		check.that(k.Qty >= 0, "%s不能小于 0", name)
	}
	for _, p := range s.Purchases {
		name := fmt.Sprintf("采购订单 %s 第 %d 行", p.Number, p.Line)
		check.numbered("采购订单", p.Number)
		check.once("采购订单行", p.Number, p.Line)
		check.known(name, p.Material)
		check.that(purchaseStatuses[p.Status], "%s 的状态无法识别", name)
		check.that(p.Qty >= 0 && p.Open >= 0, "%s 的数量不能小于 0", name)
		check.that(p.Expected != 0, "%s 没有预计到货日期", name)
	}
	for _, p := range s.Plans {
		name := "计划订单 " + p.Number
		check.numbered("计划订单", p.Number)
		check.once("计划订单", p.Number)
		check.known(name, p.Material)
		check.that(materialKinds[p.Kind], "%s 的类型无法识别", name)
		check.that(p.Converted >= 0 && p.Converted <= p.Qty, "%s 的已转数量不正确", name)
	}
	for _, c := range s.Changes {
		name := "工程变更 " + c.Number
		check.numbered("工程变更", c.Number)
		check.known(name, c.Product, c.Material)
		check.that(changeActions[c.Action], "%s 的变更类型无法识别", name)
		check.that(c.Effective != 0, "%s 没有生效日期", name)
	}
	for _, r := range s.Receipts {
		name := "到货单 " + r.Number
		check.numbered("到货单", r.Number)
		check.known(name, r.Material)
		check.that(r.Ordered != 0 && r.Received >= r.Ordered, "%s 的下单或到货日期不正确", name)
	}
	return check.err
}

// checker keeps the first problem found.
type checker struct {
	materials map[string]bool
	seen      map[string]bool
	err       error
}

func (c *checker) that(ok bool, format string, args ...any) {
	if !ok && c.err == nil {
		c.err = fmt.Errorf(format, args...)
	}
}

func (c *checker) known(name string, materials ...string) {
	for _, material := range materials {
		c.that(c.materials[material], "%s 中的物料 %s 不存在", name, material)
	}
}

func (c *checker) numbered(kind, number string) {
	c.that(number != "", "有%s没有单号", kind)
}

func (c *checker) once(kind string, key ...any) {
	id := kind + " " + strings.TrimSuffix(fmt.Sprintln(key...), "\n")
	c.that(!c.seen[id], "%s重复", id)
	c.seen[id] = true
}
