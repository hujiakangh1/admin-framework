package lingxing

import (
	"context"
	"time"
)

type Client interface {
	TestConnection(ctx context.Context) error
	ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error)
	UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error)
	UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error)
}

type SalesOrder struct {
	OrderNo       string
	UpdatedAt     time.Time
	BillDate      time.Time
	CustomerCode  string
	CurrencyCode  string
	SaleOrgCode   string
	SettleOrgCode string
	StoreName     string
	PlatformName  string
	Remark        string
	Lines         []SalesOrderLine
}

type SalesOrderLine struct {
	SKU           string
	WarehouseCode string
	Quantity      float64
	UnitPrice     float64
	Amount        float64
}

type ProductSKUPayload struct {
	ExternalCode  string
	SKUCode       string
	Name          string
	BaseUnitCode  string
	CategoryCode  string
	BrandCode     string
	Specification string
	Barcode       string
	Weight        float64
	Volume        float64
	Remark        string
}

type ProductSKUResult struct {
	ProductID string
	SKUID     string
	SKUCode   string
}

type WarehousePayload struct {
	ExternalCode     string
	Code             string
	Name             string
	OrganizationCode string
	WarehouseType    string
	Address          string
	Remark           string
}

type WarehouseResult struct {
	WarehouseID   string
	WarehouseCode string
}
