package hub

import (
	"sync"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

// connections shares one client per system between all flows, so they share its
// session and its one-request-at-a-time rule.
type connections struct {
	db            *gorm.DB
	kingdeeClient shared[*kingdee.HTTPClient]
	feishuClient  shared[*feishu.HTTPClient]
}

func (c *connections) kingdee() (*kingdee.HTTPClient, error) {
	return c.kingdeeClient.get(c.db, integration.NewKingdeeClient)
}

func (c *connections) feishu() (*feishu.HTTPClient, error) {
	return c.feishuClient.get(c.db, integration.NewFeishuClient)
}

// shared keeps the client of a default connection until that is changed.
type shared[T any] struct {
	mu       sync.Mutex
	client   T
	configID uint // 0 while there is no client
	savedAt  time.Time
}

func (s *shared[T]) get(db *gorm.DB, open func(*gorm.DB, uint) (T, integrationModel.KingdeeLingxingConfig, error)) (T, error) {
	client, config, err := open(db, 0)
	if err != nil {
		var none T
		return none, transport.WithClass(transport.ClassConnection, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.configID != config.ID || !s.savedAt.Equal(config.UpdatedAt) {
		s.client, s.configID, s.savedAt = client, config.ID, config.UpdatedAt
	}
	return s.client, nil
}
