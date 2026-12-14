package connectors_test

import (
	"context"
	"errors"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

func TestHTTPClientUnimplementedMethodsReturnNotImplemented(t *testing.T) {
	ctx := context.Background()
	kd := kingdee.NewHTTPClient(integrationModel.KingdeeLingxingConfig{}, nil)
	lx := lingxing.NewHTTPClient(integrationModel.KingdeeLingxingConfig{}, nil)

	_, err := kd.ListEnabledOrdinaryWarehouses(ctx, nil)
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = kd.ListSellableOrdinaryMaterials(ctx, nil)
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = kd.FindSalesOrderByExternalNo(ctx, "SO-1")
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = kd.CreateSalesOrder(ctx, kingdee.SalesOrderPayload{})
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = lx.ListShippedOrCompletedSalesOrders(ctx, nil, nil, nil)
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = lx.UpsertWarehouse(ctx, lingxing.WarehousePayload{})
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
	_, err = lx.UpsertProductSKU(ctx, lingxing.ProductSKUPayload{})
	require.True(t, errors.Is(err, transport.ErrNotImplemented), err)
}
