

package integration

const (
	SystemTypeKingdee  = "kingdee"
	SystemTypeLingxing = "lingxing"
)

const (
	SyncTypeSalesOrderLingxingToKingdee = "sales_order_lingxing_to_kingdee"
	SyncTypeWarehouseKingdeeToLingxing  = "warehouse_kingdee_to_lingxing"
	SyncTypeMaterialKingdeeToLingxing   = "material_kingdee_to_lingxing"
)

const (
	TargetBizTypeSalesOrder = "sales_order"
	TargetBizTypeWarehouse  = "warehouse"
	TargetBizTypeProductSKU = "product_sku"
)

const (
	SyncStatusPending    = "pending"
	SyncStatusProcessing = "processing"
	SyncStatusSuccess    = "success"
	SyncStatusFailed     = "failed"
	SyncStatusRetrying   = "retrying"
	SyncStatusIgnored    = "ignored"
)

const (
	TriggerTypeManual    = "manual"
	TriggerTypeScheduled = "scheduled"
	TriggerTypeRetry     = "retry"
)

const (
	RunStatusRunning       = "running"
	RunStatusSuccess       = "success"
	RunStatusPartialFailed = "partial_failed"
	RunStatusFailed        = "failed"
)

const (
	ErrorCodeAuthFailed       = "auth_failed"
	ErrorCodeMappingMissing   = "mapping_missing"
	ErrorCodeValidationFailed = "validation_failed"
	ErrorCodeRateLimited      = "rate_limited"
	ErrorCodeNetworkError     = "network_error"
	ErrorCodeRemoteError      = "remote_error"
	ErrorCodeInternalError    = "internal_error"
)

const (
	MappingTypeCustomer     = "customer"
	MappingTypeMaterial     = "material"
	MappingTypeWarehouse    = "warehouse"
	MappingTypeCurrency     = "currency"
	MappingTypeOrganization = "organization"
)
