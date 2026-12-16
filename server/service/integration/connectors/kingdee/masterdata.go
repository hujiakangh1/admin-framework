package kingdee

import (
	"context"
	"fmt"
	"sort"
	"time"
)

const (
	warehouseFields = "FNumber,FName,FUseOrgId.FNumber,FStockProperty,FAddress,FDescription,FModifyDate"
	warehouseFilter = "FForbidStatus='A' AND FDocumentStatus='C' AND FStockProperty='1'"
	materialFields  = "FNumber,FName,FBaseUnitId.FNumber,FMaterialGroup.FNumber,FSpecification,FBARCODE,FGROSSWEIGHT,FVOLUME,FDescription,FModifyDate,FUseOrgId.FNumber"
	// Ordinary materials: purchased (1) and self-made (2).
	materialFilter = "FForbidStatus='A' AND FDocumentStatus='C' AND FIsSale='1' AND FErpClsID IN ('1','2')"
)

// Paging orders by modify time plus the primary key, so rows sharing a
// modify time cannot move across page boundaries.
func (c *HTTPClient) masterDataFilter(base string, updatedAfter *time.Time) (string, error) {
	options, err := c.options()
	if err != nil {
		return "", err
	}
	filter := base + modifiedAfter(updatedAfter)
	if options.UseOrgNumber != "" {
		filter += " AND FUseOrgId.FNumber=" + quote(options.UseOrgNumber)
	}
	return filter, nil
}

func (c *HTTPClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error) {
	filter, err := c.masterDataFilter(warehouseFilter, updatedAfter)
	if err != nil {
		return nil, err
	}
	rows, err := c.queryAll(ctx, billQuery{FormID: "BD_STOCK", FieldKeys: warehouseFields, FilterString: filter, OrderString: "FModifyDate ASC,FStockId ASC"}, "kingdee warehouse query")
	if err != nil {
		return nil, err
	}
	latest := map[string]Warehouse{}
	for _, row := range rows {
		w := Warehouse{Code: cellString(row, 0), Name: cellString(row, 1), OrganizationCode: cellString(row, 2), WarehouseType: cellString(row, 3), Address: cellString(row, 4), Remark: cellString(row, 5)}
		if w.UpdatedAt, err = modifyTime(row, 6, w.Code); err != nil {
			return nil, err
		}
		if old, ok := latest[w.Code]; !ok || w.UpdatedAt.After(old.UpdatedAt) {
			latest[w.Code] = w
		}
	}
	result := make([]Warehouse, 0, len(latest))
	for _, w := range latest {
		result = append(result, w)
	}
	sort.Slice(result, func(i, j int) bool {
		return lessByTime(result[i].UpdatedAt, result[j].UpdatedAt, result[i].Code, result[j].Code)
	})
	return result, nil
}

func (c *HTTPClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error) {
	filter, err := c.masterDataFilter(materialFilter, updatedAfter)
	if err != nil {
		return nil, err
	}
	rows, err := c.queryAll(ctx, billQuery{FormID: "BD_MATERIAL", FieldKeys: materialFields, FilterString: filter, OrderString: "FModifyDate ASC,FMaterialId ASC"}, "kingdee material query")
	if err != nil {
		return nil, err
	}
	latest := map[string]Material{}
	for _, row := range rows {
		m := Material{
			Code:          cellString(row, 0),
			Name:          cellString(row, 1),
			BaseUnitCode:  cellString(row, 2),
			CategoryCode:  cellString(row, 3),
			Specification: cellString(row, 4),
			Barcode:       cellString(row, 5),
			Weight:        cellFloat(row, 6),
			Volume:        cellFloat(row, 7),
			Remark:        cellString(row, 8),
		}
		if m.UpdatedAt, err = modifyTime(row, 9, m.Code); err != nil {
			return nil, err
		}
		if old, ok := latest[m.Code]; !ok || m.UpdatedAt.After(old.UpdatedAt) {
			latest[m.Code] = m
		}
	}
	result := make([]Material, 0, len(latest))
	for _, m := range latest {
		result = append(result, m)
	}
	sort.Slice(result, func(i, j int) bool {
		return lessByTime(result[i].UpdatedAt, result[j].UpdatedAt, result[i].Code, result[j].Code)
	})
	return result, nil
}

func modifyTime(row []any, i int, code string) (time.Time, error) {
	t, err := parseKingdeeTime(cellString(row, i))
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid_response: kingdee record %s has an invalid modify time", code)
	}
	return t, nil
}

func lessByTime(a, b time.Time, codeA, codeB string) bool {
	if !a.Equal(b) {
		return a.Before(b)
	}
	return codeA < codeB
}
