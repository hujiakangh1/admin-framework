package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// newUsageTestDB uses a file: every connection to ":memory:" would get its own
// empty database.
func newUsageTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "usage.db")+"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"), &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	return db
}

func get(t *testing.T, client *http.Client, url string) {
	t.Helper()
	response, err := client.Get(url)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
}

func usage(t *testing.T, db *gorm.DB, configID uint) int64 {
	t.Helper()
	calls, err := APIUsage(db, configID, time.Now())
	require.NoError(t, err)
	return calls
}

func TestCountingClientCountsEveryRequest(t *testing.T) {
	db := newUsageTestDB(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()
	first, second := CountingHTTPClient(db, 1), CountingHTTPClient(db, 2)
	require.Equal(t, 30*time.Second, first.Timeout)
	require.Zero(t, usage(t, db, 1))
	for range 3 {
		get(t, first, server.URL)
	}
	get(t, first, server.URL+"/fail")
	get(t, second, server.URL)
	require.EqualValues(t, 4, usage(t, db, 1))
	require.EqualValues(t, 1, usage(t, db, 2))
}

func TestUsageDayIsChinaTime(t *testing.T) {
	db := newUsageTestDB(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	late := time.Date(2026, 12, 25, 16, 30, 0, 0, time.UTC)
	require.NoError(t, countCall(db, 1, late))
	var row integrationModel.HubAPIUsage
	require.NoError(t, db.First(&row).Error)
	require.Equal(t, "2026-12-26", row.Day)
	calls, err := APIUsage(db, 1, late)
	require.NoError(t, err)
	require.EqualValues(t, 1, calls)
	calls, err = APIUsage(db, 1, late.Add(-time.Hour))
	require.NoError(t, err)
	require.Zero(t, calls)
}

func TestCountingClientConcurrent(t *testing.T) {
	db := newUsageTestDB(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	now := time.Now()
	errs := make([]error, 20)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = countCall(db, 1, now)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	var rows []integrationModel.HubAPIUsage
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.EqualValues(t, 20, rows[0].Calls)
}

func TestCountingFailureDoesNotBreakCall(t *testing.T) {
	db := newUsageTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	get(t, CountingHTTPClient(db, 1), server.URL)
}

func TestLingxingSyncCountsKingdeeCalls(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", testSecretKey)
	db := newUsageTestDB(t)
	migrateIntegrationModels(t, db)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubAPIUsage{}))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"LoginResultType":1}`))
	}))
	defer server.Close()
	kd := saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeKingdee, AccountID: "acct", AppKey: "app", IsActive: true, IsDefault: true})
	require.NoError(t, db.Model(&kd).Update("base_url", server.URL).Error)
	saveKingdeeConnection(t, db, integrationModel.KingdeeLingxingConfig{SystemType: integrationModel.SystemTypeLingxing, IsActive: true, IsDefault: true})

	runtime, err := NewDefaultRuntime(db)
	require.NoError(t, err)
	client, _, err := runtime.clients()
	require.NoError(t, err)
	require.NoError(t, client.(interface{ TestConnection(context.Context) error }).TestConnection(context.Background()))
	require.EqualValues(t, 1, usage(t, db, kd.ID))

	generic, _, err := NewKingdeeClient(db, 0)
	require.NoError(t, err)
	require.NoError(t, generic.TestConnection(context.Background()))
	require.EqualValues(t, 2, usage(t, db, kd.ID))
}
