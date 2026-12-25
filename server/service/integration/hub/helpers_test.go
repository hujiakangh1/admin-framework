package hub

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const testKey = "0123456789abcdef0123456789abcdef"

var testStart = time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)

const mysqlVariable = "HUB_TEST_MYSQL_DSN"

// newHubTestDB returns empty hub tables. It uses a file, because every
// connection to ":memory:" would get its own empty database.
func newHubTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openHubDB(t, filepath.Join(t.TempDir(), "hub.db"))
	prepareHubDB(t, db)
	return db
}

// openHubDB opens the SQLite file at path, or the MySQL database named by
// HUB_TEST_MYSQL_DSN.
func openHubDB(t *testing.T, path string) *gorm.DB {
	t.Helper()
	dialector := sqlite.Open(sqliteDSN(path))
	if dsn := os.Getenv(mysqlVariable); dsn != "" {
		dialector = mysql.New(mysql.Config{DSN: dsn, DefaultStringSize: 191}) // as in production
	}
	db, err := gorm.Open(dialector, &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true, // as in production
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func prepareHubDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	models := []any{&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubTaskLog{}, &integrationModel.HubDocLink{}, &integrationModel.HubSourceItem{}, &integrationModel.HubAPIUsage{}, &integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingMapping{}, &system.SysUser{}}
	require.NoError(t, db.AutoMigrate(models...))
	if os.Getenv(mysqlVariable) != "" {
		for _, model := range models {
			require.NoError(t, db.Unscoped().Where("1 = 1").Delete(model).Error)
		}
	}
}

func sqliteDSN(path string) string {
	return path + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
}

// testClock is a clock the test moves by hand.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func testCodec(t *testing.T, key string) *integration.SecretCodec {
	t.Helper()
	codec, err := integration.NewSecretCodec(key)
	require.NoError(t, err)
	return codec
}

func okStep(context.Context, *Exec) error { return nil }

func twoSteps(name string) Flow {
	return Flow{Name: name, Title: name, Steps: []Step{{Name: "one", Title: "第一步", Run: okStep}, {Name: "two", Title: "第二步", Run: okStep}}}
}

func loadTask(t *testing.T, db *gorm.DB, bizKey string) integrationModel.HubTask {
	t.Helper()
	var tasks []integrationModel.HubTask
	require.NoError(t, db.Find(&tasks).Error)
	for _, task := range tasks {
		if task.BizKey == bizKey {
			return task
		}
	}
	t.Fatalf("no task %q", bizKey)
	return integrationModel.HubTask{}
}

func loadLogs(t *testing.T, db *gorm.DB, taskID uint) []integrationModel.HubTaskLog {
	t.Helper()
	var logs []integrationModel.HubTaskLog
	require.NoError(t, db.Where("task_id = ?", taskID).Order("id").Find(&logs).Error)
	return logs
}

func logResults(logs []integrationModel.HubTaskLog) []string {
	results := make([]string, len(logs))
	for i, log := range logs {
		results[i] = log.Step + ":" + log.Result
	}
	return results
}
