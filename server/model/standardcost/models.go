// Package standardcost holds the tables of the monthly comparison of actual
// and standard cost. Amounts are whole cents.
package standardcost

import "time"

const (
	ItemMaterialUsage = "material_usage"
	ItemMaterialPrice = "material_price"
	ItemLaborUsage    = "labor_usage"
	ItemLaborRate     = "labor_rate"
	ItemOverhead      = "overhead"
)

// Setting has the single row 1. Every write locks it first, so writes of this
// module run one after another.
type Setting struct {
	ID        uint      `gorm:"primarykey;autoIncrement:false" json:"-"`
	Percent   float64   `gorm:"type:decimal(8,2);not null;comment:差异率界限，百分数" json:"percent"`
	MinCents  int64     `gorm:"not null;comment:金额界限，分" json:"-"`
	UpdatedBy uint      `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

func (Setting) TableName() string { return "cost_settings" }

// Month is one imported month with the limits that apply to it.
type Month struct {
	Month      string     `gorm:"primarykey;size:7;comment:月份，如 2026-11"`
	FileName   string     `gorm:"size:255;not null;comment:上传的文件名"`
	Percent    float64    `gorm:"type:decimal(8,2);not null;comment:差异率界限，百分数"`
	MinCents   int64      `gorm:"not null;comment:金额界限，分"`
	Pending    int        `gorm:"not null;comment:还没有写原因的差异数"`
	ImportedBy uint       `gorm:"comment:上传人"`
	ImportedAt time.Time  `gorm:"not null"`
	ClosedBy   uint       `gorm:"comment:完成人"`
	ClosedAt   *time.Time `gorm:"comment:完成时间，空为未完成"`
}

func (Month) TableName() string { return "cost_months" }

type Product struct {
	ID     uint    `gorm:"primarykey"`
	Month  string  `gorm:"size:7;index;not null"`
	Code   string  `gorm:"size:100;not null;comment:产品编码"`
	Name   string  `gorm:"size:255;not null;comment:产品名称"`
	Output float64 `gorm:"type:decimal(20,6);not null;comment:完工数量"`

	UnitHours    float64 `gorm:"type:decimal(20,6);not null;comment:单位标准工时"`
	LaborRate    float64 `gorm:"type:decimal(20,6);not null;comment:标准人工费率"`
	OverheadRate float64 `gorm:"type:decimal(20,6);not null;comment:标准制造费率"`
	ActualHours  float64 `gorm:"type:decimal(20,6);not null;comment:实际工时"`

	StdMaterial    int64 `gorm:"not null"`
	StdLabor       int64 `gorm:"not null"`
	StdOverhead    int64 `gorm:"not null"`
	ActualMaterial int64 `gorm:"not null"`
	ActualLabor    int64 `gorm:"not null"`
	ActualOverhead int64 `gorm:"not null"`

	MaterialUsage int64 `gorm:"not null;comment:材料用量差"`
	MaterialPrice int64 `gorm:"not null;comment:材料价格差"`
	LaborUsage    int64 `gorm:"not null;comment:人工效率差"`
	LaborRateDiff int64 `gorm:"not null;comment:人工费率差"`
	Overhead      int64 `gorm:"not null;comment:制造费用差"`
}

func (Product) TableName() string { return "cost_products" }

type Material struct {
	ID        uint    `gorm:"primarykey"`
	Month     string  `gorm:"size:7;index;not null"`
	ProductID uint    `gorm:"index;not null"`
	Code      string  `gorm:"size:100;not null;comment:物料编码"`
	Name      string  `gorm:"size:255;not null;comment:物料名称"`
	Unit      string  `gorm:"size:32;not null;comment:单位"`
	UnitUsage float64 `gorm:"type:decimal(20,6);not null;comment:单位标准用量"`
	StdPrice  float64 `gorm:"type:decimal(20,6);not null;comment:标准单价"`
	ActualQty float64 `gorm:"type:decimal(20,6);not null;comment:实际用量"`
	Std       int64   `gorm:"not null;comment:标准金额，分"`
	Actual    int64   `gorm:"not null;comment:实际金额，分"`
	Usage     int64   `gorm:"column:usage_diff;not null;comment:用量差，分"`
	Price     int64   `gorm:"column:price_diff;not null;comment:价格差，分"`
}

func (Material) TableName() string { return "cost_materials" }

// Note is the reason of one difference. It counts while the difference is
// still the amount that it was written for.
type Note struct {
	ID          uint   `gorm:"primarykey"`
	Month       string `gorm:"size:7;index;not null"`
	ProductCode string `gorm:"size:100;not null;comment:产品编码"`
	Item        string `gorm:"size:32;not null;comment:差异项目"`
	Cents       int64  `gorm:"not null;comment:写原因时的差异金额，分"`
	Reason      string `gorm:"size:500;not null;comment:原因"`
	AuthorID    uint   `gorm:"comment:填写人"`
	Author      string `gorm:"size:100;comment:填写人姓名"`
	UpdatedAt   time.Time
}

func (Note) TableName() string { return "cost_notes" }
