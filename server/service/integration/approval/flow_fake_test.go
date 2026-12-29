package approval

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const approvalNoField = "F_ABC_FeishuNo"

// flowStart is when the forms of the fixture start.
var flowStart = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// request is an approval in the fake Feishu.
type request struct {
	form, code, serial, status string
	started, ended             time.Time
	reverted                   bool
	revertedCode, modifiedCode string
	widgets                    []string
	unlisted                   bool // approved, but the query leaves it out
}

type fakeFeishu struct {
	mu       sync.Mutex
	requests []*request
	fail     map[string]string // replies by instance or approval code
	calls    []string          // "list A-1", "read I1"; no tokens or users
	ranges   [][2]int64        // of the queries
	noToken  bool
}

func millisOf(t time.Time) string {
	if t.IsZero() {
		return "0"
	}
	return strconv.FormatInt(t.UnixMilli(), 10)
}

func (f *fakeFeishu) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	last := path.Base(r.URL.Path)
	send := func(data any) {
		encoded, _ := json.Marshal(map[string]any{"code": 0, "data": data})
		_, _ = w.Write(encoded)
	}
	switch {
	case last == "internal" && f.noToken:
		fmt.Fprint(w, `{"code":10014,"msg":"app secret invalid"}`)
	case last == "internal":
		fmt.Fprint(w, `{"code":0,"tenant_access_token":"t","expire":7200}`)
	case strings.Contains(r.URL.Path, "/users/"):
		send(map[string]any{"user": map[string]any{"employee_no": "E001"}})
	case last == "query":
		var query struct {
			ApprovalCode string `json:"approval_code"`
			From         string `json:"instance_start_time_from"`
			To           string `json:"instance_start_time_to"`
		}
		_ = json.Unmarshal(body, &query)
		f.calls = append(f.calls, "list "+query.ApprovalCode)
		if reply := f.fail[query.ApprovalCode]; reply != "" {
			fmt.Fprint(w, reply)
			return
		}
		from, _ := strconv.ParseInt(query.From, 10, 64)
		to, _ := strconv.ParseInt(query.To, 10, 64)
		f.ranges = append(f.ranges, [2]int64{from, to})
		list := []any{}
		for _, q := range f.requests {
			started := q.started.UnixMilli()
			if q.form == query.ApprovalCode && q.status == "APPROVED" && !q.reverted && !q.unlisted && started >= from && started <= to {
				list = append(list, map[string]any{"instance": map[string]any{"code": q.code, "serial_id": q.serial, "status": "approved", "start_time": millisOf(q.started), "end_time": millisOf(q.ended)}})
			}
		}
		send(map[string]any{"instance_list": list, "has_more": false})
	default:
		f.calls = append(f.calls, "read "+last)
		for _, q := range f.requests {
			if q.code == last && f.fail[last] == "" {
				send(map[string]any{
					"instance_code": q.code, "approval_code": q.form, "serial_number": q.serial, "status": q.status, "open_id": "ou_1",
					"end_time": millisOf(q.ended), "reverted": q.reverted, "reverted_instance_code": q.revertedCode, "modified_instance_code": q.modifiedCode,
					"form": "[" + strings.Join(q.widgets, ",") + "]",
				})
				return
			}
		}
		fmt.Fprint(w, f.fail[last])
		if f.fail[last] == "" {
			fmt.Fprint(w, `{"code":1390003,"msg":"instance code not found"}`)
		}
	}
}

// takeCalls returns the calls since the last time.
func (f *fakeFeishu) takeCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := f.calls
	f.calls = nil
	return calls
}

// document is one that the flows saved in the fake Kingdee.
type document struct {
	id, number, externalNo string
	model                  map[string]any
}

// fakeBooks is a fake Kingdee with base data and the documents of the flows.
type fakeBooks struct {
	t         *testing.T
	mu        sync.Mutex
	rows      map[string]string // base data by form
	documents map[string][]document
	services  []string         // called so far, in order
	saves     []map[string]any // whole requests
	refuse    string           // why nothing can be saved
	loseReply bool             // the next save works, but nobody hears of it
	offline   bool
}

var externalNoFilter = regexp.MustCompile(`^` + approvalNoField + ` (?:=|IN) \(?'(.*)'\)?$`)

func (b *fakeBooks) serve(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	service := strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "Service.")+len("Service."):], ".common.kdsvc")
	b.services = append(b.services, service)
	if b.offline {
		panic(http.ErrAbortHandler)
	}
	if service == "LoginByAppSecret" {
		http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s"})
		fmt.Fprint(w, `{"LoginResultType":1}`)
		return
	}
	var body struct {
		FormID string         `json:"formid"`
		Data   map[string]any `json:"data"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber() // amounts stay as they were written
	if err := decoder.Decode(&body); err != nil {
		b.t.Errorf("unreadable request: %v", err)
	}
	switch service {
	case "ExecuteBillQuery":
		form := fmt.Sprint(body.Data["FormId"])
		if !strings.Contains(fmt.Sprint(body.Data["FieldKeys"]), approvalNoField) {
			rows := b.rows[form]
			if rows == "" || fmt.Sprint(body.Data["StartRow"]) != "0" {
				rows = "[]"
			}
			fmt.Fprint(w, rows)
			return
		}
		filter := externalNoFilter.FindStringSubmatch(fmt.Sprint(body.Data["FilterString"]))
		if filter == nil {
			b.t.Errorf("unknown filter %v", body.Data["FilterString"])
			return
		}
		rows := [][]string{}
		for _, d := range b.documents[form] {
			if fmt.Sprint(body.Data["StartRow"]) != "0" {
				break
			}
			if slices.ContainsFunc(strings.Split(filter[1], "','"), func(no string) bool { return strings.EqualFold(d.externalNo, no) }) {
				rows = append(rows, []string{d.id, d.number, d.externalNo})
			}
		}
		_ = json.NewEncoder(w).Encode(rows)
	case "Save":
		b.saves = append(b.saves, body.Data)
		if b.refuse != "" {
			fmt.Fprintf(w, `{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":11,"Errors":[{"Message":%q}]}}}`, b.refuse)
			return
		}
		model, _ := body.Data["Model"].(map[string]any)
		id := strconv.Itoa(1000 + len(b.saves))
		d := document{id: id, number: "NO" + id, externalNo: fmt.Sprint(model[approvalNoField]), model: model}
		b.documents[body.FormID] = append(b.documents[body.FormID], d)
		if b.loseReply {
			b.loseReply = false
			panic(http.ErrAbortHandler)
		}
		fmt.Fprintf(w, `{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":%s,"Number":%q}}`, d.id, d.number)
	default:
		b.t.Errorf("the flows must not call %s", service)
	}
}

// change edits the fake while no flow is running.
func (b *fakeBooks) change(edit func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	edit()
}

type flowFixture struct {
	t      *testing.T
	db     *gorm.DB
	now    time.Time // of the flows
	feishu *fakeFeishu
	books  *fakeBooks
	flows  []hub.Flow
	runner *hub.Runner
	logs   *observer.ObservedLogs
}

// newFlowFixture saves the expense form A-1 and the payment form P-1, both
// switched on from flowStart, and an approved request for each: I1 and I2.
//
// Its flows do not poll, so that a test decides which tasks there are.
func newFlowFixture(t *testing.T) *flowFixture { return newFixture(t, false) }

// newPollFixture is newFlowFixture with flows that poll.
func newPollFixture(t *testing.T) *flowFixture { return newFixture(t, true) }

func newFixture(t *testing.T, polls bool) *flowFixture {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "approval.db")+"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubTaskLog{}, &integrationModel.HubDocLink{}, &integrationModel.HubSourceItem{}, &integrationModel.HubAPIUsage{},
		&integrationModel.HubApprovalForm{}, &integrationModel.HubApprovalItem{}, &integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingMapping{},
	))
	f := &flowFixture{t: t, db: db, now: flowStart.AddDate(0, 0, 20), feishu: &fakeFeishu{fail: map[string]string{}}}
	f.books = &fakeBooks{t: t, documents: map[string][]document{}, rows: map[string]string{
		"BD_NEWSTAFF": `[["1","N1","x","ORG","A","C","D01","P1"]]`,
		"BD_Expense":  `[["1","6601","差旅费","A","C"]]`,
		"BD_Supplier": `[["1","S01","甲公司","A","C"]]`,
	}}
	feishuServer := httptest.NewServer(http.HandlerFunc(f.feishu.serve))
	kingdeeServer := httptest.NewServer(http.HandlerFunc(f.books.serve))
	t.Cleanup(feishuServer.Close)
	t.Cleanup(kingdeeServer.Close)
	configs, err := integration.NewRuntimeConfigService(db)
	require.NoError(t, err)
	for _, req := range []integrationReq.SaveConfigReq{
		{SystemType: integrationModel.SystemTypeFeishu, BaseURL: feishuServer.URL, AppKey: "cli_test", AppSecret: "s", ExtraConfigJSON: "{}"},
		{SystemType: integrationModel.SystemTypeKingdee, BaseURL: kingdeeServer.URL, AccountID: "db", Username: "u", AppKey: "a", AppSecret: "s", ExtraConfigJSON: `{"approvalNoField":"` + approvalNoField + `"}`},
	} {
		req.Name, req.IsActive, req.IsDefault = req.SystemType, true, true
		_, err = configs.SaveConfig(req)
		require.NoError(t, err)
	}
	f.addForm(PurposeExpense, "A-1", "日常报销", ready(t))
	f.addForm(PurposePayment, "P-1", "付款申请", payment(t))
	f.addExpense("A-1", "I1", flowStart.AddDate(0, 0, 1))
	f.addRequest(&request{
		form: "P-1", code: "I2", serial: "S-I2", ended: flowStart.AddDate(0, 0, 1),
		widgets: []string{`{"id":"p1","name":"收款单位","type":"input","value":"甲公司"}`, `{"id":"p2","name":"付款金额","type":"amount","value":8000` + cny + `}`},
	})
	core, logs := observer.New(zapcore.InfoLevel)
	f.logs = logs
	for _, d := range documentFlows {
		d.now = func() time.Time { return f.now }
		flow := d.flow()
		if !polls {
			flow.Poll = nil
		}
		f.flows = append(f.flows, flow)
	}
	f.runner = hub.NewRunner(db, f.flows, zap.New(core))
	t.Cleanup(func() { f.runner.Stop(); f.runner.Wait() })
	for _, flow := range f.flows {
		f.enableFlow(flow.Name, true)
	}
	return f
}

func (f *flowFixture) enableFlow(name string, enabled bool) {
	f.t.Helper()
	_, err := hub.UpdateFlow(f.db, f.flows, hub.FlowSettings{Flow: name, Enabled: enabled, IntervalMinutes: 10}, time.Now())
	require.NoError(f.t, err)
}

// payment is the payment preset with every field filled in.
func payment(t *testing.T) Config {
	t.Helper()
	_, config := preset(t, PurposePayment)
	config.WidgetNames = map[string]string{"p1": "收款单位", "p2": "付款金额"}
	for key, value := range map[string]string{
		"FBILLTYPEID.FNumber": "FKSQ01", "FCONTACTUNIT.FNumber": "p1", "FRECTUNIT.FNumber": "p1", "FPAYORGID.FNumber": "101", "FSETTLEORGID.FNumber": "101",
	} {
		config.Fields[config.index(t, key, false)].Value = value
	}
	config.set(t, "FSETTLETYPEID.FNumber", SourceFixed, "JSFS04")
	config.set(t, "FPAYPURPOSEID.FNumber", SourceFixed, "SFKYT08")
	config.set(t, "FAPPLYAMOUNTFOR", SourceWidget, "p2")
	require.Empty(t, config.Missing())
	return config
}

func (f *flowFixture) addForm(purpose, code, name string, config Config) Form {
	f.t.Helper()
	form := Form{Config: config}
	form.Purpose, form.ApprovalCode, form.Name = purpose, code, name
	form, err := SaveForm(f.db, form, 1)
	require.NoError(f.t, err)
	start := flowStart
	return f.switchForm(form.ID, true, &start)
}

func (f *flowFixture) switchForm(id uint, enabled bool, startAt *time.Time) Form {
	f.t.Helper()
	form, err := SetEnabled(f.db, EnableRequest{ID: id, Enabled: enabled, StartAt: startAt}, 1, f.now)
	require.NoError(f.t, err)
	return form
}

func (f *flowFixture) formOf(code string) Form {
	f.t.Helper()
	form, err := findForm(f.db, code)
	require.NoError(f.t, err)
	require.NotNil(f.t, form)
	return *form
}

// addRequest adds an approved request that started an hour before it ended.
func (f *flowFixture) addRequest(q *request) *request {
	f.feishu.mu.Lock()
	defer f.feishu.mu.Unlock()
	if q.status == "" {
		q.status = "APPROVED"
	}
	if q.started.IsZero() {
		q.started = q.ended.Add(-time.Hour)
	}
	f.feishu.requests = append(f.feishu.requests, q)
	return q
}

func (f *flowFixture) addExpense(form, code string, ended time.Time) *request {
	return f.addRequest(&request{form: form, code: code, serial: "S-" + code, ended: ended, widgets: []string{reasonWidget, totalWidget, table(row("差旅费", "300.5"))}})
}

// edit changes a request while no flow is running.
func (f *flowFixture) edit(code string, change func(*request)) {
	f.t.Helper()
	f.feishu.mu.Lock()
	defer f.feishu.mu.Unlock()
	for _, q := range f.feishu.requests {
		if q.code == code {
			change(q)
			return
		}
	}
	f.t.Fatalf("no request %s", code)
}

// enqueue adds a task the way the polling does.
func (f *flowFixture) enqueue(flowIndex int, in task, version int64) {
	f.t.Helper()
	codec, err := integration.NewRuntimeCodec()
	require.NoError(f.t, err)
	change := hub.Change{BizKey: "S-" + in.InstanceCode + "_" + in.InstanceCode, Version: version, Payload: in}
	_, err = hub.NewQueue(f.db, codec, time.Now).Enqueue(f.flows[flowIndex], []hub.Change{change}, time.Time{})
	require.NoError(f.t, err)
}

// expense runs a task for an instance of the expense form.
func (f *flowFixture) expense(code string) integrationModel.HubTask {
	f.t.Helper()
	f.enqueue(0, task{ApprovalCode: "A-1", InstanceCode: code}, 1)
	f.round()
	return f.task(code)
}

// round makes everything due and runs it. Flows that a test has switched off
// stay off, and holds are lifted.
func (f *flowFixture) round() {
	f.t.Helper()
	past := time.Now().Add(-time.Minute).UTC()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Updates(map[string]any{"next_poll_at": past, "hold_until": nil, "hold_reason": ""}).Error)
	require.NoError(f.t, f.db.Model(&integrationModel.HubTask{}).Where("next_run_at IS NOT NULL").Update("next_run_at", past).Error)
	f.runner.Tick(time.Now())
	f.runner.Wait()
}

func (f *flowFixture) task(instanceCode string) integrationModel.HubTask {
	f.t.Helper()
	var tasks []integrationModel.HubTask
	require.NoError(f.t, f.db.Where("biz_key LIKE ?", "%"+instanceCode).Find(&tasks).Error)
	require.Len(f.t, tasks, 1)
	return tasks[0]
}

func (f *flowFixture) flowRow(name string) integrationModel.HubFlow {
	f.t.Helper()
	var row integrationModel.HubFlow
	require.NoError(f.t, f.db.Where("flow = ?", name).First(&row).Error)
	return row
}

// history returns the results of a task's log with their messages.
func (f *flowFixture) history(taskID uint) (lines []string) {
	f.t.Helper()
	var logs []integrationModel.HubTaskLog
	require.NoError(f.t, f.db.Where("task_id = ?", taskID).Order("id").Find(&logs).Error)
	for _, log := range logs {
		lines = append(lines, strings.TrimSuffix(log.Result+": "+log.Message, ": "))
	}
	return lines
}

// retry does what a person does after putting a problem right.
func (f *flowFixture) retry(id uint) {
	f.t.Helper()
	result, err := hub.NewAdmin(f.db, f.flows).Act(hub.Action{Name: hub.ActionRetry, IDs: []uint{id}, OperatorID: 1}, time.Now())
	require.NoError(f.t, err)
	require.Equal(f.t, 1, result.Done, result.Skipped)
	f.round()
}

func (f *flowFixture) documents(form string) []document {
	f.books.mu.Lock()
	defer f.books.mu.Unlock()
	return f.books.documents[form]
}

// breakTable makes writes of one table fail until the returned function is
// called.
func (f *flowFixture) breakTable(table string) (mend func()) {
	f.t.Helper()
	var broken sync.Map
	broken.Store(table, true)
	require.NoError(f.t, f.db.Callback().Create().Before("gorm:create").Register("test:break_"+table, func(tx *gorm.DB) {
		if _, found := broken.Load(tx.Statement.Table); found {
			_ = tx.AddError(errors.New("disk full"))
		}
	}))
	return func() { broken.Delete(table) }
}
