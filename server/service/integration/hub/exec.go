package hub

import (
	"encoding/json"
	"errors"
	"fmt"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Exec is what a step works with.
type Exec struct {
	BizKey  string
	Version int64

	payload     []byte
	taskID      uint
	flow        string
	db          *gorm.DB
	connections *connections
	note        string // of the current step
}

// Decode reads the source data into v.
func (x *Exec) Decode(v any) error {
	if err := json.Unmarshal(x.payload, v); err != nil {
		// The decoding error may quote the data.
		return Manual("payload_invalid", "来源数据的格式与流程不符")
	}
	return nil
}

// Kingdee returns the client of the default connection.
func (x *Exec) Kingdee() (*kingdee.HTTPClient, error) { return x.connections.kingdee() }

// Feishu returns the client of the default connection.
func (x *Exec) Feishu() (*feishu.HTTPClient, error) { return x.connections.feishu() }

// DB is for the flow's own tables. The hub's tables belong to the hub.
func (x *Exec) DB() *gorm.DB { return x.db }

// Note says something about a step that succeeds, e.g. why there was nothing to
// do. It is stored and shown like the texts of Manual.
func (x *Exec) Note(text string) { x.note = text }

// Mapping translates a source code. Without a mapping the task goes to a
// person, because retrying cannot help.
func (x *Exec) Mapping(mappingType, sourceSystem, sourceCode, targetSystem string) (string, error) {
	code, err := integration.NewKingdeeLingxingMappingService(x.db).
		FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, integration.DefaultProfileID)
	if errors.Is(err, integration.ErrMappingMissing) {
		return "", Manual("mapping_missing", fmt.Sprintf("缺少映射：%s %s", mappingType, sourceCode))
	}
	return code, err
}

// FirstMapping is Mapping for the first of sourceCodes that has one.
func (x *Exec) FirstMapping(mappingType, sourceSystem string, sourceCodes []string, targetSystem string) (string, error) {
	missing := Manual("mapping_missing", fmt.Sprintf("缺少映射：%s，来源没有编码", mappingType))
	for i, sourceCode := range sourceCodes {
		code, err := x.Mapping(mappingType, sourceSystem, sourceCode, targetSystem)
		var manual *manualError
		if !errors.As(err, &manual) {
			return code, err
		}
		if i == 0 {
			missing = err
		}
	}
	return "", missing
}

// Link returns the target document saved for sourceNo, or nil.
func (x *Exec) Link(sourceNo, targetType string) (*integrationModel.HubDocLink, error) {
	var links []integrationModel.HubDocLink
	err := x.db.Where("key_hash = ?", integrationModel.HubKeyHash(x.flow, sourceNo, targetType)).Limit(1).Find(&links).Error
	if err != nil || len(links) == 0 {
		return nil, err
	}
	return &links[0], nil
}

// SaveLink records the target document of sourceNo, replacing an earlier one.
func (x *Exec) SaveLink(sourceNo, targetSystem, targetType string, ref kingdee.Ref) error {
	return x.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"task_id", "target_system", "target_id", "target_no", "source_version", "updated_at"}),
	}).Create(&integrationModel.HubDocLink{
		KeyHash:       integrationModel.HubKeyHash(x.flow, sourceNo, targetType),
		TaskID:        x.taskID,
		Flow:          x.flow,
		SourceNo:      sourceNo,
		TargetSystem:  targetSystem,
		TargetType:    targetType,
		TargetID:      ref.ID,
		TargetNo:      ref.Number,
		SourceVersion: x.Version,
	}).Error
}

type manualError struct{ code, message string }

func (e *manualError) Error() string { return e.code + ": " + e.message }

// Manual makes a step hand its task to a person instead of retrying. Both
// texts are stored and shown, so they must not hold source data beyond codes.
func Manual(code, message string) error { return &manualError{code: code, message: message} }

type failureKind int

const (
	failureRetry failureKind = iota
	failureManual
	failureConnection
	failureWait
)

// failure is an error as it is stored and shown.
type failure struct {
	kind          failureKind
	code, message string
	// hidden means the error says more than message, which only the service
	// log may show.
	hidden bool
}

const internalErrorCode = "internal_error"

// classify decides what happens after err. Only the text of a Manual or
// classified error itself is kept: anything around it, and every other error,
// may contain SQL or source data. internalMessage stands for the latter.
func classify(err error, internalMessage string) failure {
	var manual *manualError
	if errors.As(err, &manual) {
		return failure{failureManual, manual.code, manual.message, err.Error() != manual.Error()}
	}
	var wait *waitError
	if errors.As(err, &wait) {
		return failure{failureWait, waitingCode, wait.reason, err.Error() != wait.Error()}
	}
	var classified *transport.Error
	if !errors.As(err, &classified) {
		return failure{failureRetry, internalErrorCode, internalMessage, true}
	}
	f := failure{failureRetry, string(classified.Class), classified.Error(), err.Error() != classified.Error()}
	if classified.Code != 0 {
		f.code = fmt.Sprintf("%s:%d", classified.Class, classified.Code)
	}
	switch classified.Class {
	case transport.ClassRejected:
		f.kind = failureManual
	case transport.ClassConnection:
		f.kind = failureConnection
	}
	return f
}
