package hr

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const sourceField = "F_BS_ID"

// record is one Kingdee document, by field name as in queries.
type record map[string]string

// fakeKingdee keeps documents and answers the calls the flows make. It knows
// only filters of the form A = 'x' AND B IN ('y',1).
type fakeKingdee struct {
	t      *testing.T
	server *httptest.Server

	mu     sync.Mutex
	nextID int
	forms  map[string][]record
	calls  int
	writes []string // "Save 101 FName", "Audit 101"

	refuseAudited bool   // audited documents cannot be changed
	refuseUnAudit bool   // e.g. used by other documents
	refuseName    string // no document may get this name
	refuseSubmit  bool
	dropCreates   bool // creates are saved but never answered
	dropUnAudit   bool // the network fails right after the next un-audit
	offline       bool
	wrongKey      bool // updates create a document, as with a wrong key field
}

func newFakeKingdee(t *testing.T) *fakeKingdee {
	f := &fakeKingdee{t: t, nextID: 100, forms: map[string][]record{}}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

const (
	accepted = `{"Result":{"ResponseStatus":{"IsSuccess":true}}}`
	refusal  = `{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":11,"Errors":[{"Message":"不允许"}]}}}`
)

func (f *fakeKingdee) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.offline {
		panic(http.ErrAbortHandler)
	}
	service := strings.TrimSuffix(r.URL.Path[strings.LastIndex(r.URL.Path, "Service.")+len("Service."):], ".common.kdsvc")
	if service == "LoginByAppSecret" {
		http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s"})
		fmt.Fprint(w, `{"LoginResultType":1}`)
		return
	}
	var body struct {
		FormID    string `json:"formid"`
		Operation string `json:"opNumber"`
		Data      struct {
			FormId, FieldKeys, FilterString string
			StartRow                        int
			Ids                             string
			NeedUpDateFields                []string
			Model                           map[string]any
		} `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		f.t.Errorf("unreadable request: %v", err)
	}
	switch service {
	case "ExecuteBillQuery":
		if body.Data.StartRow > 0 {
			fmt.Fprint(w, `[]`)
			return
		}
		rows := [][]any{}
		for _, rec := range f.match(body.Data.FormId, body.Data.FilterString) {
			var row []any
			for _, key := range strings.Split(body.Data.FieldKeys, ",") {
				row = append(row, rec[key])
			}
			rows = append(rows, row)
		}
		encoded, _ := json.Marshal(rows)
		fmt.Fprint(w, string(encoded))
	case "Save":
		reply := f.save(body.FormID, body.Data.Model, body.Data.NeedUpDateFields)
		if reply == "" {
			panic(http.ErrAbortHandler) // the connection breaks
		}
		fmt.Fprint(w, reply)
	default:
		name := service
		if service == "ExecuteOperation" {
			name = body.Operation
		}
		fmt.Fprint(w, f.operate(body.FormID, name, strings.Split(body.Data.Ids, ",")))
	}
}

var condition = regexp.MustCompile(`^(\S+) (?:= '(.*)'|IN \((.*)\))$`)

func (f *fakeKingdee) match(form, filter string) (found []record) {
	for _, rec := range f.forms[form] {
		matches := true
		for _, part := range strings.Split(filter, " AND ") {
			if part == "" {
				continue
			}
			parsed := condition.FindStringSubmatch(part)
			if parsed == nil {
				f.t.Errorf("unknown filter %q", filter)
				return nil
			}
			values := []string{strings.ReplaceAll(parsed[2], "''", "'")}
			if parsed[3] != "" {
				values = strings.Split(strings.ReplaceAll(parsed[3], "'", ""), ",")
			}
			// Kingdee's database ignores case.
			matches = matches && slices.ContainsFunc(values, func(v string) bool { return strings.EqualFold(v, rec[parsed[1]]) })
		}
		if matches {
			found = append(found, rec)
		}
	}
	return found
}

// flatten turns {"FParentID":{"FNumber":"D1"}} into "FParentID.FNumber".
func flatten(model map[string]any) record {
	flat := record{}
	for key, value := range model {
		if nested, ok := value.(map[string]any); ok {
			for inner, v := range flatten(nested) {
				flat[key+"."+inner] = v
			}
			continue
		}
		flat[key] = fmt.Sprint(value)
	}
	return flat
}

func (f *fakeKingdee) save(form string, model map[string]any, fields []string) string {
	values := flatten(model)
	id := values["FDEPTID"]
	if f.refuseName != "" && values["FName"] == f.refuseName {
		return refusal
	}
	if id == "0" || f.wrongKey {
		f.nextID++
		id = strconv.Itoa(f.nextID)
		values["FDEPTID"], values["FDocumentStatus"], values["FForbidStatus"] = id, "A", "A"
		f.forms[form] = append(f.forms[form], values)
		f.writes = append(f.writes, "Create "+id)
		if f.dropCreates {
			return ""
		}
		return f.saved(values)
	}
	for _, rec := range f.forms[form] {
		if rec["FDEPTID"] != id {
			continue
		}
		inReview := rec["FDocumentStatus"] == "B"
		if rec["FForbidStatus"] == forbidden || inReview || f.refuseAudited && rec["FDocumentStatus"] == audited || f.below(form, values["FParentID.FNumber"], rec["FNumber"]) {
			return refusal
		}
		f.writes = append(f.writes, "Update "+id+" "+strings.Join(fields, ","))
		for key, value := range values {
			rec[key] = value
		}
		return f.saved(rec)
	}
	return refusal
}

// below tells whether the department with this number is under upper.
func (f *fakeKingdee) below(form, number, upper string) bool {
	for range 10 {
		if number == "" {
			return false
		}
		if number == upper {
			return true
		}
		next := ""
		for _, rec := range f.forms[form] {
			if rec["FNumber"] == number {
				next = rec["FParentID.FNumber"]
			}
		}
		number = next
	}
	return true
}

func (f *fakeKingdee) saved(rec record) string {
	return fmt.Sprintf(`{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":%s,"Number":%q}}`, rec["FDEPTID"], rec["FNumber"])
}

func (f *fakeKingdee) operate(form, name string, ids []string) string {
	field, from, to := "FDocumentStatus", "", ""
	switch name {
	case "Submit":
		from, to = "AD", "B"
	case "Audit":
		from, to = "B", "C"
	case "UnAudit":
		from, to = "C", "D"
	case "Forbid":
		field, from, to = "FForbidStatus", "A", "B"
	case "Enable":
		field, from, to = "FForbidStatus", "B", "A"
	default:
		f.t.Errorf("unexpected operation %q", name)
		return refusal
	}
	if name == "UnAudit" && f.refuseUnAudit || name == "Submit" && f.refuseSubmit {
		return refusal
	}
	for _, rec := range f.forms[form] {
		if !slices.Contains(ids, rec["FDEPTID"]) {
			continue
		}
		if !strings.Contains(from, rec[field]) {
			return refusal
		}
		rec[field] = to
		f.writes = append(f.writes, name+" "+rec["FDEPTID"])
	}
	if name == "UnAudit" && f.dropUnAudit {
		f.dropUnAudit, f.offline = false, true
	}
	return accepted
}

// change edits the fake while no flow is running.
func (f *fakeKingdee) change(edit func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	edit()
}

// takeWrites returns the writes since the last call.
func (f *fakeKingdee) takeWrites() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	writes := f.writes
	f.writes = nil
	return writes
}

// add stores a department that Kingdee already has.
func (f *fakeKingdee) add(id, number, name, parent, org, sourceID string) record {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec := record{"FDEPTID": id, "FNumber": number, "FName": name, "FParentID.FNumber": parent, "FUseOrgId.FNumber": org, "FCreateOrgId.FNumber": org, "FDocumentStatus": "C", "FForbidStatus": "A", sourceField: sourceID}
	f.forms["BD_Department"] = append(f.forms["BD_Department"], rec)
	return rec
}

// department returns the only department with this Beisen ID.
func (f *fakeKingdee) department(oid int64) record {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []record
	for _, rec := range f.forms["BD_Department"] {
		if rec[sourceField] == strconv.FormatInt(oid, 10) {
			found = append(found, rec)
		}
	}
	require.Len(f.t, found, 1, "department %d", oid)
	return found[0]
}

// fixture runs the real flow against both fakes.
type fixture struct {
	t             *testing.T
	db            *gorm.DB
	runner        *hub.Runner
	kingdee       *fakeKingdee
	organizations []beisen.Organization
}

func newFixture(t *testing.T, kingdeeOptions string) *fixture {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "hr.db")+"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubTaskLog{}, &integrationModel.HubDocLink{}, &integrationModel.HubSourceItem{}, &integrationModel.HubAPIUsage{}, &integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingMapping{}))

	f := &fixture{t: t, db: db, kingdee: newFakeKingdee(t)}
	beisenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			fmt.Fprint(w, `{"access_token":"t"}`)
			return
		}
		var rows []map[string]any
		for _, o := range f.organizations {
			status := 0
			if o.Active {
				status = 1
			}
			rows = append(rows, map[string]any{"oId": o.OID, "pOIdOrgAdmin": o.ParentOID, "code": o.Code, "name": o.Name, "broadType": o.BroadType, "status": status, "isVirtualOrg": o.Virtual})
		}
		encoded, _ := json.Marshal(map[string]any{"code": "200", "data": map[string]any{"1": rows}})
		fmt.Fprint(w, string(encoded))
	}))
	t.Cleanup(beisenServer.Close)

	codec, err := integration.NewRuntimeCodec()
	require.NoError(t, err)
	configs := integration.NewKingdeeLingxingConfigService(db, codec, nil, nil)
	for _, req := range []integrationReq.SaveConfigReq{
		{Name: "北森", SystemType: integrationModel.SystemTypeBeisen, BaseURL: beisenServer.URL, AppKey: "a", AppSecret: "s", ExtraConfigJSON: `{"rootOrgId":1}`, IsActive: true, IsDefault: true},
		{Name: "金蝶", SystemType: integrationModel.SystemTypeKingdee, BaseURL: f.kingdee.server.URL, AccountID: "acct", AppKey: "a", AppSecret: "s", Username: "u", ExtraConfigJSON: kingdeeOptions, IsActive: true, IsDefault: true},
	} {
		_, err := configs.SaveConfig(req)
		require.NoError(t, err)
	}
	_, err = hub.UpdateFlow(db, Flows(), hub.FlowSettings{Flow: departmentFlow, Enabled: true, IntervalMinutes: 30}, time.Now())
	require.NoError(t, err)
	f.runner = hub.NewRunner(db, Flows(), zap.NewNop())
	return f
}

// newDepartments is a fixture with the root company mapped to organization 100.
func newDepartments(t *testing.T, organizations ...beisen.Organization) *fixture {
	t.Helper()
	f := newFixture(t, `{"beisenIdField":"`+sourceField+`"}`)
	f.organizations = append([]beisen.Organization{company(1, 0, "ROOT")}, organizations...)
	f.mapCompany("ROOT", "100")
	return f
}

func (f *fixture) mapCompany(code, organization string) {
	f.t.Helper()
	require.NoError(f.t, f.db.Create(&integrationModel.KingdeeLingxingMapping{
		MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeBeisen, SourceCode: code,
		TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: organization, ProfileID: integration.DefaultProfileID, IsActive: true,
	}).Error)
}

// organization returns the Beisen organization to edit.
func (f *fixture) organization(oid int64) *beisen.Organization {
	f.t.Helper()
	i := slices.IndexFunc(f.organizations, func(o beisen.Organization) bool { return o.OID == oid })
	require.GreaterOrEqual(f.t, i, 0)
	return &f.organizations[i]
}

// round polls and runs everything that waits for a later time.
func (f *fixture) round() {
	f.t.Helper()
	past := time.Now().Add(-time.Minute).UTC()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("1 = 1").Updates(map[string]any{"next_poll_at": past, "hold_until": nil}).Error)
	require.NoError(f.t, f.db.Model(&integrationModel.HubTask{}).Where("next_run_at IS NOT NULL").Update("next_run_at", past).Error)
	require.Equal(f.t, 1, f.runner.Tick(time.Now()))
	f.runner.Wait()
	var flow integrationModel.HubFlow
	require.NoError(f.t, f.db.First(&flow).Error)
	require.Equal(f.t, integrationModel.HubPollSuccess, flow.LastPollStatus, flow.LastPollMessage)
}

func (f *fixture) task(oid int64) integrationModel.HubTask {
	f.t.Helper()
	var task integrationModel.HubTask
	require.NoError(f.t, f.db.Where("biz_key = ?", strconv.FormatInt(oid, 10)).First(&task).Error)
	return task
}

// requireTask checks how a department's task ended; code is empty on success.
func (f *fixture) requireTask(oid int64, status, code string) integrationModel.HubTask {
	f.t.Helper()
	task := f.task(oid)
	require.Equal(f.t, []string{status, code}, []string{task.Status, task.LastErrorCode}, "department %d: %s", oid, task.LastErrorMessage)
	return task
}

func (f *fixture) retry(oid int64) {
	f.t.Helper()
	result, err := hub.NewAdmin(f.db, Flows()).Act(hub.Action{Name: hub.ActionRetry, IDs: []uint{f.task(oid).ID}}, time.Now())
	require.NoError(f.t, err)
	require.Equal(f.t, 1, result.Done)
}
