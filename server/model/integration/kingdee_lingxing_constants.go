package integration

const (
	SystemTypeKingdee  = "kingdee"
	SystemTypeLingxing = "lingxing"
	SystemTypeBeisen   = "beisen"
	SystemTypeFeishu   = "feishu"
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
	ErrorCodeInterrupted      = "interrupted"
)

const (
	MappingTypeCustomer     = "customer"
	MappingTypeMaterial     = "material"
	MappingTypeWarehouse    = "warehouse"
	MappingTypeCurrency     = "currency"
	MappingTypeOrganization = "organization"
	MappingTypeExpenseItem  = "expense_item"
	MappingTypeSupplier     = "supplier"
	MappingTypeDepartment   = "department"
)

// ScheduleTypeRetry is the automatic plan that retries due failed records.
const ScheduleTypeRetry = "retry"

const (
	ScheduleStatusSuccess              = "success"
	ScheduleStatusPartial              = "partial"
	ScheduleStatusFailed               = "failed"
	ScheduleStatusSkippedRunning       = "skipped_running"
	ScheduleStatusSkippedNotConfigured = "skipped_not_configured"
	ScheduleStatusNothingToRetry       = "nothing_to_retry"
)

// ScheduleTypes lists every automatic plan in the order the sync center shows them.
var ScheduleTypes = []string{
	SyncTypeSalesOrderLingxingToKingdee,
	SyncTypeWarehouseKingdeeToLingxing,
	SyncTypeMaterialKingdeeToLingxing,
	ScheduleTypeRetry,
}

// ScheduleIntervals are the only frequencies, in minutes, a plan may use.
var ScheduleIntervals = []int{5, 10, 30, 60, 1440}

// DefaultScheduleIntervals keeps the frequencies of the former fixed timers.
var DefaultScheduleIntervals = map[string]int{
	SyncTypeSalesOrderLingxingToKingdee: 10,
	SyncTypeWarehouseKingdeeToLingxing:  30,
	SyncTypeMaterialKingdeeToLingxing:   60,
	ScheduleTypeRetry:                   5,
}
