package lingxing

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type lxWarehouse struct {
	ID   json.Number `json:"wid"`
	Name string      `json:"name"`
}

// Lingxing warehouse types searched for a match: 1 local, 3 overseas.
var matchedWarehouseTypes = []int{1, 3}

// UpsertWarehouse matches an existing Lingxing warehouse by name. The
// Lingxing OpenAPI cannot create warehouses, so a missing one is reported
// for the implementer to create in Lingxing.
func (c *HTTPClient) UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error) {
	if c.warehouses == nil {
		if err := c.loadWarehouses(ctx); err != nil {
			return WarehouseResult{}, err
		}
	}
	name := strings.TrimSpace(warehouse.Name)
	var matches []lxWarehouse
	for _, candidate := range c.warehouses {
		if strings.TrimSpace(candidate.Name) == name {
			matches = append(matches, candidate)
		}
	}
	switch len(matches) {
	case 0:
		return WarehouseResult{}, fmt.Errorf("not_found: 领星中没有名为“%s”的仓库，请先在领星创建同名仓库", name)
	case 1:
		id := matches[0].ID.String()
		return WarehouseResult{WarehouseID: id, WarehouseCode: id}, nil
	default:
		return WarehouseResult{}, fmt.Errorf("conflict: 领星中有多个名为“%s”的仓库，请改名后重试", name)
	}
}

func (c *HTTPClient) loadWarehouses(ctx context.Context) error {
	all := []lxWarehouse{}
	for _, kind := range matchedWarehouseTypes {
		for offset := 0; ; {
			var resp struct {
				Total int           `json:"total"`
				Data  []lxWarehouse `json:"data"`
			}
			body := map[string]any{"type": kind, "is_deleted": 0, "offset": offset, "length": orderPageSize}
			if err := c.call(ctx, "erp/sc/data/local_inventory/warehouse", "lingxing warehouse list", body, &resp); err != nil {
				return err
			}
			all = append(all, resp.Data...)
			offset += len(resp.Data)
			if len(resp.Data) == 0 || offset >= resp.Total {
				break
			}
		}
	}
	c.warehouses = all
	return nil
}

// UpsertProductSKU creates or updates a Lingxing local product keyed by SKU.
func (c *HTTPClient) UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error) {
	sku := product.SKUCode
	if sku == "" {
		sku = product.ExternalCode
	}
	body := map[string]any{"sku": sku, "product_name": product.Name}
	for key, value := range map[string]string{
		"unit":        product.BaseUnitCode,
		"model":       product.Specification,
		"category":    product.CategoryCode,
		"brand":       product.BrandCode,
		"description": product.Remark,
	} {
		if value != "" {
			body[key] = value
		}
	}
	// Kingdee weight (kg) as whole grams: the signed body carries no floats.
	if grams := int64(math.Round(product.Weight * 1000)); grams > 0 {
		body["cg_product_gross_weight"] = grams
	}
	var resp struct {
		Data struct {
			ProductID json.Number `json:"product_id"`
			SKU       string      `json:"sku"`
		} `json:"data"`
	}
	if err := c.call(ctx, "erp/sc/routing/storage/product/set", "lingxing product save", body, &resp); err != nil {
		return ProductSKUResult{}, err
	}
	id := resp.Data.ProductID.String()
	if id == "" {
		return ProductSKUResult{}, fmt.Errorf("invalid_response: lingxing product save did not return a product id for %s", sku)
	}
	if resp.Data.SKU != "" {
		sku = resp.Data.SKU
	}
	return ProductSKUResult{ProductID: id, SKUID: id, SKUCode: sku}, nil
}
