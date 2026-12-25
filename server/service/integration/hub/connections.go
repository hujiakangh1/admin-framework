package hub

import (
	"sync"
	"time"

	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

// connections shares one Kingdee client between all flows, so they share its
// login session and its one-request-at-a-time rule.
type connections struct {
	db *gorm.DB

	mu       sync.Mutex
	client   *kingdee.HTTPClient
	configID uint
	savedAt  time.Time
}

// kingdee returns the same client until the saved connection changes.
func (c *connections) kingdee() (*kingdee.HTTPClient, error) {
	client, config, err := integration.NewKingdeeClient(c.db, 0)
	if err != nil {
		return nil, transport.WithClass(transport.ClassConnection, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client == nil || c.configID != config.ID || !c.savedAt.Equal(config.UpdatedAt) {
		c.client, c.configID, c.savedAt = client, config.ID, config.UpdatedAt
	}
	return c.client, nil
}
