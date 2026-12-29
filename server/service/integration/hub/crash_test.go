package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const crashDBVariable = "HUB_CRASH_TEST_DB"

func crashFlow() Flow {
	return flowOf("f", func(ctx context.Context, x *Exec) error {
		client, err := x.Kingdee()
		if err != nil {
			return err
		}
		ref, _, err := client.Create(ctx, kingdee.CreateRequest{Form: kingdee.Form{ID: "SAL_SaleOrder"}, ExternalField: "F_EXTERNAL_NO", ExternalNo: x.BizKey})
		if err != nil {
			return err
		}
		return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, "SAL_SaleOrder", ref)
	})
}

// TestCrashChild is the process TestKilledProcessCreatesOneDocument kills.
func TestCrashChild(t *testing.T) {
	path := os.Getenv(crashDBVariable)
	if path == "" {
		t.Skip("runs only as a child process")
	}
	NewRunner(openHubDB(t, path), []Flow{crashFlow()}, zap.NewNop()).runTasks(crashFlow())
}

// rememberingKingdee keeps saved documents, by number. It reports each save
// and answers it only after proceed is closed.
type rememberingKingdee struct {
	// late: the first save counts only once it is answered, the others at once.
	late    bool
	mu      sync.Mutex
	numbers []string
	saves   int
	saved   chan struct{}
	proceed chan struct{}
}

func (k *rememberingKingdee) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case strings.Contains(r.URL.Path, "LoginByAppSecret"):
		fmt.Fprint(w, `{"LoginResultType":1}`)
	case strings.Contains(r.URL.Path, "ExecuteBillQuery"):
		k.mu.Lock()
		defer k.mu.Unlock()
		rows := [][]any{}
		for i, number := range k.numbers {
			rows = append(rows, []any{i + 1, fmt.Sprintf("SO%d", i+1), number})
		}
		_ = json.NewEncoder(w).Encode(rows)
	case strings.Contains(r.URL.Path, "Save"):
		encoded, _ := json.Marshal(body)
		k.mu.Lock()
		if k.saves++; k.late && k.saves == 1 {
			k.mu.Unlock()
			k.saved <- struct{}{}
			<-k.proceed
			k.mu.Lock()
			k.numbers = append(k.numbers, "E1")
			k.mu.Unlock()
			return
		}
		if strings.Contains(string(encoded), "E1") {
			k.numbers = append(k.numbers, "E1")
		}
		id := len(k.numbers)
		k.mu.Unlock()
		k.saved <- struct{}{}
		<-k.proceed
		fmt.Fprintf(w, `{"Result":{"Id":%d,"Number":"SO%d","ResponseStatus":{"IsSuccess":true,"Errors":[]}}}`, id, id)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// The process dies after Kingdee saved the document and before it could hear
// about it. The task must continue without a second document.
func TestKilledProcessCreatesOneDocument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.db")
	t.Setenv("INTEGRATION_SECRET_KEY", testKey)
	db := openHubDB(t, path)
	prepareHubDB(t, db)
	fake := &rememberingKingdee{saved: make(chan struct{}, 10), proceed: make(chan struct{})}
	server := httptest.NewServer(fake)
	defer server.Close()
	var once sync.Once
	proceed := func() { once.Do(func() { close(fake.proceed) }) }
	defer proceed()

	secret, err := testCodec(t, testKey).Encrypt("secret-value")
	require.NoError(t, err)
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingConfig{Name: "k", SystemType: integrationModel.SystemTypeKingdee, BaseURL: server.URL, AccountID: "acct", AppKey: "app", AppSecretEncrypted: secret, UsernameEncrypted: secret, IsActive: true, IsDefault: true}).Error)
	flow := crashFlow()
	_, err = UpdateFlow(db, []Flow{flow}, FlowSettings{Flow: "f", Enabled: true}, time.Now())
	require.NoError(t, err)
	_, err = NewQueue(db, testCodec(t, testKey), time.Now).Enqueue(flow, []Change{{"E1", 1, "a"}}, time.Time{})
	require.NoError(t, err)

	child := exec.Command(os.Args[0], "-test.run=^TestCrashChild$")
	child.Env = append(os.Environ(), crashDBVariable+"="+path)
	require.NoError(t, child.Start())
	exited := make(chan error, 1)
	go func() { exited <- child.Wait() }()
	select {
	case <-fake.saved:
		require.NoError(t, child.Process.Kill())
		<-exited
	case err := <-exited:
		t.Fatalf("the child ended before saving: %v", err)
	case <-time.After(30 * time.Second):
		_ = child.Process.Kill()
		t.Fatal("the child did not save")
	}
	proceed()
	require.Equal(t, integrationModel.HubStatusRunning, loadTask(t, db, "E1").Status)

	run := func(ahead time.Duration) {
		runner := NewRunner(db, []Flow{flow}, zap.NewNop())
		runner.now = func() time.Time { return time.Now().Add(ahead) }
		runner.runTasks(flow)
	}
	run(0)
	require.Equal(t, integrationModel.HubStatusRunning, loadTask(t, db, "E1").Status, "the lease has not expired yet")
	run(11 * time.Minute)
	task := loadTask(t, db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	require.Equal(t, 1, fake.saves)
	require.Equal(t, []string{"E1"}, fake.numbers)
	var links []integrationModel.HubDocLink
	require.NoError(t, db.Find(&links).Error)
	require.Len(t, links, 1)
	require.Equal(t, []any{task.ID, "1", "SO1"}, []any{links[0].TaskID, links[0].TargetID, links[0].TargetNo})
}

// The service is stopped while Kingdee is still saving, and is back before
// Kingdee is done. Looking too early would find nothing and save again.
func TestStopDuringASaveCreatesOneDocument(t *testing.T) {
	flow := crashFlow()
	f := newRunnerFixture(t, flow)
	fake := &rememberingKingdee{late: true, saved: make(chan struct{}, 10), proceed: make(chan struct{})}
	server := httptest.NewServer(fake)
	defer server.Close()
	proceed := sync.OnceFunc(func() { close(fake.proceed) })
	defer proceed()
	secret, err := testCodec(t, testKey).Encrypt("secret-value")
	require.NoError(t, err)
	require.NoError(t, f.db.Create(&integrationModel.KingdeeLingxingConfig{Name: "k", SystemType: integrationModel.SystemTypeKingdee, BaseURL: server.URL, AccountID: "acct", AppKey: "app", AppSecretEncrypted: secret, UsernameEncrypted: secret, IsActive: true, IsDefault: true}).Error)
	f.enqueue(flow, "E1", 1, "a")
	stopped := make(chan struct{})
	go func() { defer close(stopped); f.runner.runTasks(flow) }()
	select {
	case <-fake.saved:
	case <-time.After(30 * time.Second):
		t.Fatal("nothing was saved")
	}
	f.runner.Stop()
	<-stopped
	task := loadTask(t, f.db, "E1")
	require.Equal(t, []any{integrationModel.HubStatusPending, 0}, []any{task.Status, task.Attempts})

	run := func(ahead time.Duration) {
		runner := NewRunner(f.db, []Flow{flow}, zap.NewNop())
		runner.now = func() time.Time { return f.clock.Now().Add(ahead) }
		runner.runTasks(flow)
	}
	run(time.Minute)
	proceed()
	saved := func() []string {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return slices.Clone(fake.numbers)
	}
	require.Eventually(t, func() bool { return len(saved()) > 0 }, 10*time.Second, 10*time.Millisecond)
	run(5 * time.Minute)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E1").Status)
	require.Equal(t, []string{"E1"}, saved())
}
