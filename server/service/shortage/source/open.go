package source

import (
	"errors"
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"gorm.io/gorm"
)

// Open returns the configured source, mock data by default. db is only used to
// find the Kingdee connection.
func Open(c config.Shortage, db *gorm.DB) (Source, error) {
	switch c.Source {
	case "", "mock":
		var base shortage.Date
		if c.BaseDate != "" {
			var err error
			if base, err = shortage.ParseDate(c.BaseDate); err != nil {
				return nil, fmt.Errorf("shortage.base-date：%w", err)
			}
		}
		return NewMock(base, time.Now), nil
	case "kingdee":
		if c.BaseDate != "" {
			return nil, errors.New("shortage.base-date 只用于模拟数据，金蝶按当天计算")
		}
		if c.KingdeeConfigID == 0 {
			return nil, errors.New("shortage.kingdee-config-id 没有填写，不会自动使用默认连接")
		}
		if c.KingdeeFields == "" {
			return nil, errors.New("shortage.kingdee-fields 没有填写")
		}
		fields, err := ReadFields(c.KingdeeFields)
		if err != nil {
			return nil, err
		}
		client, err := integration.NewReadOnlyKingdeeClient(db, c.KingdeeConfigID)
		if err != nil {
			return nil, err
		}
		return NewKingdee(client, fields, time.Now), nil
	default:
		return nil, errors.New("shortage.source 只能是 mock 或 kingdee")
	}
}
