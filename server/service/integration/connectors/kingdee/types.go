package kingdee

import (
	"context"
	"time"
)

type Client interface {
	TestConnection(ctx context.Context) error
	ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error)
	ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error)
	FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error)
	CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error)
}

type Warehouse struct {
	Code             string
	Name             string
	OrganizationCode string
	WarehouseType    string
	Address          string
	Remark           string
	UpdatedAt        time.Time
}

type Material struct {
	Code          string
	Name          string
	BaseUnitCode  string
	CategoryCode  string
	BrandCode     string
	Specification string
	Barcode       string
	Weight        float64
	Volume        float64
	Remark        string
	UpdatedAt     time.Time
}

type SalesOrderPayload struct {
	ExternalOrderNo string
	BillDate        time.Time
	CustomerCode    string
	SaleOrgCode     string
	SettleOrgCode   string
	CurrencyCode    string
	StoreName       string
	PlatformName    string
	Remark          string
	Lines           []SalesOrderLinePayload
}

type SalesOrderLinePayload struct {
	MaterialCode  string
	WarehouseCode string
	Quantity      float64
	UnitPrice     float64
	Amount        float64
}

type SalesOrderResult struct {
	BillNo string
	BillID string
}
