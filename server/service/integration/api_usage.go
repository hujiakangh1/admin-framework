package integration

import (
	"context"
	"errors"
	"net/http"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	countedClientTimeout = 30 * time.Second
	// countTimeout keeps a slow database from delaying the call being counted.
	countTimeout = 2 * time.Second
)

// CountingHTTPClient returns an HTTP client that adds every request it sends
// to configID's usage of the day. Counting never fails a request.
func CountingHTTPClient(db *gorm.DB, configID uint) *http.Client {
	return &http.Client{Timeout: countedClientTimeout, Transport: &countingTransport{db: db, configID: configID}}
}

type countingTransport struct {
	db       *gorm.DB
	configID uint
}

func (t *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := countCall(t.db, t.configID, time.Now()); err != nil {
		zap.L().Warn("接口调用量保存失败", zap.Uint("configId", t.configID), zap.Error(err))
	}
	return http.DefaultTransport.RoundTrip(r)
}

// countCall updates first and inserts only for the first call of a day,
// because databases disagree on how an upsert refers to the stored value.
func countCall(db *gorm.DB, configID uint, now time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), countTimeout)
	defer cancel()
	db = db.WithContext(ctx)
	day := usageDay(now)
	add := func() (bool, error) {
		result := db.Model(&integrationModel.HubAPIUsage{}).
			Where("config_id = ? AND day = ?", configID, day).
			Update("calls", gorm.Expr("calls + 1"))
		return result.RowsAffected > 0, result.Error
	}
	if added, err := add(); added || err != nil {
		return err
	}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&integrationModel.HubAPIUsage{ConfigID: configID, Day: day, Calls: 1})
	if result.Error != nil || result.RowsAffected > 0 {
		return result.Error
	}
	_, err := add() // another call inserted the row in between
	return err
}

// APIUsage returns how many requests configID sent on now's day.
func APIUsage(db *gorm.DB, configID uint, now time.Time) (int64, error) {
	var row integrationModel.HubAPIUsage
	err := db.Where("config_id = ? AND day = ?", configID, usageDay(now)).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return row.Calls, err
}

// usageDay is a calendar day in China, where Kingdee counts its limits.
func usageDay(now time.Time) string { return now.In(transport.ChinaTime).Format(time.DateOnly) }
