package shortage

type (
	SupplyKind   string
	ReasonCode   string
	EvidenceKind string
)

const (
	FromStock    SupplyKind = "stock"
	FromPurchase SupplyKind = "purchase"

	EngineeringChanged ReasonCode = "engineering_change"
	StockUnavailable   ReasonCode = "stock_unavailable"
	PurchaseLate       ReasonCode = "purchase_late"
	NotPurchased       ReasonCode = "not_purchased"
	StockTaken         ReasonCode = "stock_taken"
	LeadTimeWrong      ReasonCode = "lead_time"
	Unknown            ReasonCode = "unknown"

	ByChange     EvidenceKind = "change"
	ByInspection EvidenceKind = "inspection"
	ByFreeze     EvidenceKind = "freeze"
	ByPurchase   EvidenceKind = "purchase"
	ByPlan       EvidenceKind = "plan"
	ByOrder      EvidenceKind = "order"
	ByReceipt    EvidenceKind = "receipt"
)

// ReasonNames are the names shown to people.
var ReasonNames = map[ReasonCode]string{
	EngineeringChanged: "工程变更", StockUnavailable: "库存不可用", PurchaseLate: "采购到货晚",
	NotPurchased: "未下采购", StockTaken: "库存被占用", LeadTimeWrong: "提前期不准", Unknown: "无法判断",
}

// Result holds every line with unissued demand, first needed first.
type Result struct {
	BaseDate Date   `json:"baseDate"`
	Lines    []Line `json:"lines"`
}

// Line is the calculation for one line of a production order's material list.
type Line struct {
	Order        string       `json:"order"`
	List         string       `json:"list"` // number of the material list
	Line         int          `json:"line"`
	Product      string       `json:"product"`
	ProductName  string       `json:"productName"`
	Material     string       `json:"material"`
	MaterialName string       `json:"materialName"`
	Unit         string       `json:"unit"`
	NeedDate     Date         `json:"needDate"`
	Overdue      bool         `json:"overdue"`
	Required     Qty          `json:"required"`
	Issued       Qty          `json:"issued"`
	Demand       Qty          `json:"demand"` // required and not issued
	Allocated    Qty          `json:"allocated"`
	Short        Qty          `json:"short"`
	Allocations  []Allocation `json:"allocations,omitempty"`
	Reasons      []Reason     `json:"reasons"` // the main reason first, none without a shortage
}

// Allocation is supply given to a line. Stock has a place, purchases have a
// number and a date.
type Allocation struct {
	Kind      SupplyKind `json:"kind"`
	Warehouse string     `json:"warehouse,omitempty"`
	Lot       string     `json:"lot,omitempty"`
	Number    string     `json:"number,omitempty"`
	Line      int        `json:"line,omitempty"`
	Date      Date       `json:"date,omitempty"`
	Qty       Qty        `json:"qty"`
}

// Reason is one cause of a shortage. Covers is how much of the shortage would
// be gone without it.
type Reason struct {
	Code     ReasonCode `json:"code"`
	Name     string     `json:"name"`
	Primary  bool       `json:"primary"`
	Covers   Qty        `json:"covers"`
	Evidence []Evidence `json:"evidence"`
	Advice   string     `json:"advice"`
}

// Evidence is a document behind a reason. Number is empty for stock whose
// document the ERP does not name; Warehouse and Lot tell where it is.
type Evidence struct {
	Kind      EvidenceKind `json:"kind"`
	Number    string       `json:"number,omitempty"`
	Line      int          `json:"line,omitempty"`
	Warehouse string       `json:"warehouse,omitempty"`
	Lot       string       `json:"lot,omitempty"`
	Qty       Qty          `json:"qty,omitempty"`      // that counts for this shortage
	Date      Date         `json:"date,omitempty"`     // effective, expected, needed or received
	Days      int          `json:"days,omitempty"`     // a purchase's delay or a receipt's duration
	LeadDays  int          `json:"leadDays,omitempty"` // the lead time that a receipt is compared with
}
