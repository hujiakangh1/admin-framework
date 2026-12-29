package reconcile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

const (
	orderSync = integrationModel.SyncTypeSalesOrderLingxingToKingdee
	// orderSourceDays is short because Lingxing limits how often it is asked.
	orderSourceDays = 7
	orderTargetDays = 30
)

// OrderCheck compares the shipped orders of Lingxing with Kingdee. It belongs
// to the automatic sync.
func OrderCheck() Check {
	return Check{
		Name: "lingxing_orders", Title: "领星订单 ↔ 金蝶销售订单", Run: compareOrders,
		Active: func(db *gorm.DB) (bool, error) {
			var count int64
			err := db.Model(&integrationModel.KingdeeLingxingSchedule{}).Where("schedule_type = ? AND enabled = ?", orderSync, true).Count(&count).Error
			return count > 0, err
		},
	}
}

func compareOrders(ctx context.Context, s *Sources) (Result, error) {
	var result Result
	books, err := s.Kingdee()
	if err != nil {
		return result, err
	}
	form, field, err := books.SalesOrderNoField()
	if err != nil {
		return result, err
	}
	forgotten, err := forgottenOrders(ctx, s, &result)
	if err != nil {
		return result, err
	}

	var records []integrationModel.KingdeeLingxingRecord
	err = s.DB.Select("source_biz_no", "target_biz_no").
		Where("sync_type = ? AND status = ? AND updated_at >= ?", orderSync, integrationModel.SyncStatusSuccess, s.Now.AddDate(0, 0, -orderTargetDays)).
		Order("id").Find(&records).Error
	if err != nil {
		return result, err
	}
	numbers := make([]string, 0, len(records))
	seen := map[string]bool{}
	for _, record := range records {
		if !seen[record.SourceBizNo] {
			seen[record.SourceBizNo] = true
			numbers = append(numbers, record.SourceBizNo)
		}
	}
	found, err := books.FindAllByExternalNo(ctx, form, field, numbers)
	if err != nil {
		return result, err
	}
	for _, record := range records {
		if seen[record.SourceBizNo] {
			seen[record.SourceBizNo] = false
			result.Compared++
			CompareDocument(&result, record.SourceBizNo, record.TargetBizNo, found[record.SourceBizNo])
		}
	}
	for _, number := range forgotten {
		result.Add(number, NotHandled, "领星已发货，同步中心没有这个订单的记录")
	}
	return result, nil
}

// forgottenOrders lists the shipped orders that the sync has gone past without
// leaving a record. Orders from before the first sync do not count.
func forgottenOrders(ctx context.Context, s *Sources, result *Result) ([]string, error) {
	var cursor integrationModel.KingdeeLingxingCursor
	err := s.DB.Where("sync_type = ? AND profile_id = ?", orderSync, integration.DefaultProfileID).First(&cursor).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && cursor.CursorTime == nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var first integrationModel.KingdeeLingxingRecord
	err = s.DB.Select("created_at").Where("sync_type = ?", orderSync).Order("id").First(&first).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	from, to := s.Now.AddDate(0, 0, -orderSourceDays), s.Now.Add(-Grace)
	if first.CreatedAt.After(from) {
		from = first.CreatedAt
	}
	if cursor.CursorTime.Before(to) {
		to = *cursor.CursorTime
	}
	if !from.Before(to) {
		return nil, nil
	}
	client, _, err := integration.NewLingxingClient(s.DB, 0)
	if err != nil {
		return nil, transport.WithClass(transport.ClassConnection, err)
	}
	orders, err := client.ListShippedOrderNos(ctx, from, to)
	if err != nil {
		return nil, err
	}
	var missing []string
	for start := 0; start < len(orders); start += lookupBatch {
		batch := orders[start:min(start+lookupBatch, len(orders))]
		var known []string
		err := s.DB.Model(&integrationModel.KingdeeLingxingRecord{}).Where("sync_type = ? AND source_biz_no IN ?", orderSync, batch).Pluck("source_biz_no", &known).Error
		if err != nil {
			return nil, err
		}
		recorded := map[string]bool{}
		for _, number := range known {
			recorded[number] = true
		}
		for _, number := range batch {
			if !recorded[number] {
				missing = append(missing, number)
			}
		}
	}
	result.Compared += len(missing) // the others count as records
	return missing, nil
}

const lookupBatch = 500

// CompareDocument expects exactly one Kingdee document. savedNo is the number
// it had when it was saved.
func CompareDocument(result *Result, bizKey, savedNo string, found []kingdee.Ref) {
	switch len(found) {
	case 0:
		result.Add(bizKey, TargetMissing, "平台生成过金蝶单据 "+savedNo+"，现在查不到带这个来源单号的单据")
	case 1:
	default:
		numbers := make([]string, 0, len(found))
		for _, ref := range found[:min(len(found), 5)] {
			numbers = append(numbers, ref.Number)
		}
		result.Add(bizKey, TargetRepeated, fmt.Sprintf("金蝶有 %d 张单据带同一个来源单号：%s", len(found), strings.Join(numbers, "、")))
	}
}

// ParseRunAt reads a time of day such as 06:30.
func ParseRunAt(text string) (hour, minute int, err error) {
	t, err := time.Parse("15:04", text)
	if err != nil || len(text) != 5 {
		return 0, 0, fmt.Errorf("%w：时间须写成 06:30 的形式", ErrInvalid)
	}
	return t.Hour(), t.Minute(), nil
}
