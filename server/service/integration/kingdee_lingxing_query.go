package integration

import (
	"errors"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"gorm.io/gorm"
)

const (
	defaultPageSize = 10
	maxPageSize     = 100
)

// NormalizePage applies the module's page bounds: default 10, at most 100.
func NormalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	switch {
	case pageSize > maxPageSize:
		pageSize = maxPageSize
	case pageSize <= 0:
		pageSize = defaultPageSize
	}
	return page, pageSize
}

// KingdeeLingxingQueryService reads run logs and sync records for operators.
type KingdeeLingxingQueryService struct{ db *gorm.DB }

func NewKingdeeLingxingQueryService(db *gorm.DB) *KingdeeLingxingQueryService {
	return &KingdeeLingxingQueryService{db: db}
}

func (s *KingdeeLingxingQueryService) ListRunLogs(req integrationReq.SyncLogListReq) ([]integrationModel.KingdeeLingxingRunLog, int64, error) {
	query := s.db.Model(&integrationModel.KingdeeLingxingRunLog{})
	query = whereIfSet(query, "sync_type = ?", req.SyncType)
	query = whereIfSet(query, "trigger_type = ?", req.TriggerType)
	query = whereIfSet(query, "status = ?", req.Status)
	var list []integrationModel.KingdeeLingxingRunLog
	total, err := paginate(query, req.Page, req.PageSize, &list)
	return list, total, err
}

func (s *KingdeeLingxingQueryService) ListRecords(req integrationReq.SyncRecordListReq) ([]integrationModel.KingdeeLingxingRecord, int64, error) {
	query := s.db.Model(&integrationModel.KingdeeLingxingRecord{})
	query = whereIfSet(query, "sync_type = ?", req.SyncType)
	query = whereIfSet(query, "status = ?", req.Status)
	query = whereIfSet(query, "last_error_code = ?", req.LastErrorCode)
	query = whereIfSet(query, "run_id = ?", req.RunID)
	if req.SourceBizNo != "" {
		query = query.Where("LOWER(source_biz_no) LIKE LOWER(?)", "%"+req.SourceBizNo+"%")
	}
	if req.TargetBizNo != "" {
		query = query.Where("LOWER(target_biz_no) LIKE LOWER(?)", "%"+req.TargetBizNo+"%")
	}
	var list []integrationModel.KingdeeLingxingRecord
	total, err := paginate(query, req.Page, req.PageSize, &list)
	return list, total, err
}

func (s *KingdeeLingxingQueryService) GetRecord(id uint) (integrationModel.KingdeeLingxingRecord, error) {
	var record integrationModel.KingdeeLingxingRecord
	if id == 0 {
		return record, ErrStateNotFound
	}
	err := s.db.First(&record, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return record, ErrStateNotFound
	}
	return record, err
}

func whereIfSet(query *gorm.DB, clause, value string) *gorm.DB {
	if value == "" {
		return query
	}
	return query.Where(clause, value)
}

func paginate(query *gorm.DB, page, pageSize int, dest interface{}) (int64, error) {
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return 0, err
	}
	page, pageSize = NormalizePage(page, pageSize)
	err := query.Order("id DESC").Limit(pageSize).Offset((page - 1) * pageSize).Find(dest).Error
	return total, err
}
