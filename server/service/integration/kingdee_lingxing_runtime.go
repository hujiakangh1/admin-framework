package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"gorm.io/gorm"
)

// DefaultProfileID is the mapping profile in use; there is only one so far.
const DefaultProfileID = "default"

var (
	// ErrRuntimeNotConfigured means a system has no active default connection.
	ErrRuntimeNotConfigured = errors.New("integration runtime is not configured")
	// ErrSyncAlreadyRunning means a run of the same sync type is in progress.
	ErrSyncAlreadyRunning = errors.New("a sync of the same type is already running")
	// ErrInvalidSyncRequest wraps every manual sync parameter problem.
	ErrInvalidSyncRequest = errors.New("invalid sync request")
)

// syncLocks keeps one run per sync type in this process.
var syncLocks = map[string]*sync.Mutex{
	integrationModel.SyncTypeSalesOrderLingxingToKingdee: {},
	integrationModel.SyncTypeWarehouseKingdeeToLingxing:  {},
	integrationModel.SyncTypeMaterialKingdeeToLingxing:   {},
}

// ManualSyncInput is a validated request to run one sync type.
type ManualSyncInput struct {
	SyncType    string
	TriggerType string
	StartTime   *time.Time
	EndTime     *time.Time
	FullSync    bool
}

// ParseManualSyncInput validates options against what each sync type supports.
func ParseManualSyncInput(syncType string, req integrationReq.ManualSyncReq) (ManualSyncInput, error) {
	input := ManualSyncInput{SyncType: syncType, TriggerType: integrationModel.TriggerTypeManual, FullSync: req.FullSync}
	if _, ok := syncLocks[syncType]; !ok {
		return input, fmt.Errorf("%w: unsupported sync type %q", ErrInvalidSyncRequest, syncType)
	}
	var err error
	if input.StartTime, err = parseOptionalTime("startTime", req.StartTime); err != nil {
		return input, err
	}
	if input.EndTime, err = parseOptionalTime("endTime", req.EndTime); err != nil {
		return input, err
	}
	if input.StartTime != nil && input.EndTime != nil && input.StartTime.After(*input.EndTime) {
		return input, fmt.Errorf("%w: startTime must not be after endTime", ErrInvalidSyncRequest)
	}
	isSalesOrder := syncType == integrationModel.SyncTypeSalesOrderLingxingToKingdee
	if isSalesOrder && req.FullSync {
		return input, fmt.Errorf("%w: sales order sync does not support fullSync", ErrInvalidSyncRequest)
	}
	if !isSalesOrder && (input.StartTime != nil || input.EndTime != nil) {
		return input, fmt.Errorf("%w: only sales order sync accepts a time range", ErrInvalidSyncRequest)
	}
	return input, nil
}

func parseOptionalTime(field, value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be an RFC3339 time", ErrInvalidSyncRequest, field)
	}
	return &parsed, nil
}

// ClientFactory builds connector clients from the saved default configurations.
type ClientFactory func(kingdeeConfig, lingxingConfig integrationModel.KingdeeLingxingConfig) (kingdee.Client, lingxing.Client, error)

// KingdeeLingxingRuntime wires saved configurations, connectors and sync services.
type KingdeeLingxingRuntime struct {
	db      *gorm.DB
	factory ClientFactory
}

func NewKingdeeLingxingRuntime(db *gorm.DB, factory ClientFactory) *KingdeeLingxingRuntime {
	return &KingdeeLingxingRuntime{db: db, factory: factory}
}

// NewDefaultRuntime uses the deployment key and the real HTTP connectors.
func NewDefaultRuntime(db *gorm.DB) (*KingdeeLingxingRuntime, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	codec, err := NewRuntimeCodec()
	if err != nil {
		return nil, err
	}
	return NewKingdeeLingxingRuntime(db, func(kd, lx integrationModel.KingdeeLingxingConfig) (kingdee.Client, lingxing.Client, error) {
		kdCredentials, err := decryptCredentials(codec, kd)
		if err != nil {
			return nil, nil, err
		}
		lxCredentials, err := decryptCredentials(codec, lx)
		if err != nil {
			return nil, nil, err
		}
		return kingdee.NewHTTPClient(kd, CountingHTTPClient(db, kd.ID), kdCredentials), lingxing.NewHTTPClient(lx, nil, lxCredentials), nil
	}), nil
}

// NewRuntimeCodec reads the deployment key from the environment.
func NewRuntimeCodec() (*SecretCodec, error) {
	key := os.Getenv("INTEGRATION_SECRET_KEY")
	if key == "" {
		return nil, errors.New("INTEGRATION_SECRET_KEY is required for integration configuration")
	}
	codec, err := NewSecretCodec(key)
	if err != nil {
		return nil, errors.New("INTEGRATION_SECRET_KEY must contain 16, 24, or 32 bytes")
	}
	return codec, nil
}

// NewRuntimeConfigService keeps the key out of the readable system configuration.
func NewRuntimeConfigService(db *gorm.DB) (*KingdeeLingxingConfigService, error) {
	codec, err := NewRuntimeCodec()
	if err != nil {
		return nil, err
	}
	return NewKingdeeLingxingConfigService(db, codec, nil, nil), nil
}

// Run executes one sync type with the active default connections. Errors
// returned before a run starts leave no run log; later errors come with the
// finished run so callers can show its counts and summary.
func (r *KingdeeLingxingRuntime) Run(ctx context.Context, input ManualSyncInput) (integrationModel.KingdeeLingxingRunLog, error) {
	lock, ok := syncLocks[input.SyncType]
	if !ok {
		return integrationModel.KingdeeLingxingRunLog{}, fmt.Errorf("%w: unsupported sync type %q", ErrInvalidSyncRequest, input.SyncType)
	}
	if !lock.TryLock() {
		return integrationModel.KingdeeLingxingRunLog{}, ErrSyncAlreadyRunning
	}
	defer lock.Unlock()

	kdClient, lxClient, err := r.clients()
	if err != nil {
		return integrationModel.KingdeeLingxingRunLog{}, err
	}
	mapping := NewKingdeeLingxingMappingService(r.db)
	state := NewKingdeeLingxingStateService(r.db)
	now := time.Now()
	switch input.SyncType {
	case integrationModel.SyncTypeSalesOrderLingxingToKingdee:
		return NewKingdeeLingxingSalesOrderService(r.db, mapping, state, lxClient, kdClient).RunSalesOrderSync(ctx, SalesOrderSyncOptions{TriggerType: input.TriggerType, ProfileID: DefaultProfileID, StartTime: input.StartTime, EndTime: input.EndTime, Now: now})
	case integrationModel.SyncTypeWarehouseKingdeeToLingxing:
		return NewKingdeeLingxingWarehouseService(r.db, mapping, state, kdClient, lxClient).RunWarehouseSync(ctx, WarehouseSyncOptions{TriggerType: input.TriggerType, ProfileID: DefaultProfileID, FullSync: input.FullSync, Now: now})
	default:
		return NewKingdeeLingxingMaterialService(r.db, mapping, state, kdClient, lxClient).RunMaterialSync(ctx, MaterialSyncOptions{TriggerType: input.TriggerType, ProfileID: DefaultProfileID, FullSync: input.FullSync, Now: now})
	}
}

func (r *KingdeeLingxingRuntime) clients() (kingdee.Client, lingxing.Client, error) {
	configs := NewKingdeeLingxingConfigService(r.db, nil, nil, nil)
	var missing []string
	kd, err := configs.GetDefaultConfig(integrationModel.SystemTypeKingdee)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		missing = append(missing, integrationModel.SystemTypeKingdee)
	} else if err != nil {
		return nil, nil, err
	}
	lx, err := configs.GetDefaultConfig(integrationModel.SystemTypeLingxing)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		missing = append(missing, integrationModel.SystemTypeLingxing)
	} else if err != nil {
		return nil, nil, err
	}
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("%w: no active default connection for %s", ErrRuntimeNotConfigured, strings.Join(missing, ", "))
	}
	return r.factory(kd, lx)
}
