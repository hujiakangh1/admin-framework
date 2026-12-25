package kingdee

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

type documentOperation struct {
	service string
	run     func(*HTTPClient, context.Context, Form, []string) error
}

var documentOperations = []documentOperation{
	{"Submit", (*HTTPClient).Submit},
	{"Audit", (*HTTPClient).Audit},
	{"UnAudit", (*HTTPClient).UnAudit},
}

func operationReply(code int) string {
	return fmt.Sprintf(`{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":%d,"Errors":[{"Message":"no"}]}}}`, code)
}

func statusRows(values ...[]any) func(*http.Request, map[string]any) string {
	return func(_ *http.Request, body map[string]any) string { return singlePage(body, values...) }
}

func TestSubmitAuditUnAuditRequests(t *testing.T) {
	for _, op := range documentOperations {
		t.Run(op.service, func(t *testing.T) {
			f := newFakeKingdee(t)
			f.handlers[op.service] = func(r *http.Request, body map[string]any) string {
				require.Equal(t, map[string]any{"formid": "BD_X", "data": map[string]any{"Numbers": []any{"A1", "A2"}}}, body)
				return `{"Result":{"ResponseStatus":{"IsSuccess":true}}}`
			}
			require.NoError(t, op.run(f.client(""), context.Background(), testForm, []string{"A1", " A2 ", "A1"}))
			require.Equal(t, int32(1), f.count(op.service).Load())
			require.Zero(t, f.count("ExecuteBillQuery").Load())
		})
	}
}

func TestOperationAcceptsAlreadyReachedStatus(t *testing.T) {
	reached := map[string]string{"Submit": "BC", "Audit": "C", "UnAudit": "AD"}
	for _, op := range documentOperations {
		for _, reply := range []string{operationReply(12), "HTTP 502", "<html>"} {
			for _, status := range []string{"A", "B", "C", "D"} {
				f := newFakeKingdee(t)
				f.handlers[op.service] = saved(reply)
				f.handlers["ExecuteBillQuery"] = statusRows([]any{"A1", status}, []any{"A1", status})
				err := op.run(f.client(""), context.Background(), testForm, []string{"A1"})
				if want := reached[op.service]; status == want[:1] || status == want[len(want)-1:] {
					require.NoError(t, err, "%s %s %s", op.service, reply, status)
				} else {
					require.Error(t, err, "%s %s %s", op.service, reply, status)
				}
			}
		}
	}
}

func TestStatusesQuery(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "FNumber,FDocumentStatus", data["FieldKeys"])
		require.Equal(t, "FNumber IN ('A1','B''2')", data["FilterString"])
		require.Equal(t, "FXID ASC", data["OrderString"])
		return singlePage(body, []any{"A1", "A"}, []any{"A1", "C"}, []any{"B'2", "B"})
	}
	got, err := f.client("").Statuses(context.Background(), testForm, []string{"A1", "B'2"})
	require.NoError(t, err)
	require.Equal(t, map[string][]string{"A1": {"A", "C"}, "B'2": {"B"}}, got)
}

func TestOperationKeepsErrorWhenNotReached(t *testing.T) {
	for name, values := range map[string][][]any{
		"one of two":               {{"A1", "C"}, {"A2", "B"}},
		"missing number":           {{"A1", "C"}},
		"other organization's row": {{"A1", "C"}, {"A2", "C"}, {"A2", "A"}},
	} {
		f := newFakeKingdee(t)
		f.handlers["Audit"] = lookups(operationReply(12), "HTTP 502")
		f.handlers["ExecuteBillQuery"] = statusRows(values...)
		c := f.client("")
		err := c.Audit(context.Background(), testForm, []string{"A1", "A2"})
		require.EqualError(t, err, "remote_error: kingdee BD_X audit failed: no", name)
		require.Equal(t, transport.ClassRejected, transport.ClassOf(err), name)
		require.Equal(t, 12, transport.CodeOf(err), name)
		err = c.Audit(context.Background(), testForm, []string{"A1", "A2"})
		require.Equal(t, transport.ClassUnknown, transport.ClassOf(err), name)
	}
}

func TestOperationKeepsErrorWhenStatusQueryFails(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Audit"] = saved(operationReply(11))
	f.handlers["ExecuteBillQuery"] = saved("HTTP 500")
	err := f.client("").Audit(context.Background(), testForm, []string{"A1"})
	require.EqualError(t, err, "remote_error: kingdee BD_X audit failed: no")
	require.Equal(t, 11, transport.CodeOf(err))
}

func TestOperationSkipsStatusOnTransientError(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Audit"] = saved(operationReply(13))
	f.handlers["ExecuteBillQuery"] = statusRows([]any{"A1", "C"})
	err := f.client("").Audit(context.Background(), testForm, []string{"A1"})
	require.Equal(t, transport.ClassTransient, transport.ClassOf(err))
	require.Zero(t, f.count("ExecuteBillQuery").Load())
}

func TestOperationValidatesNumbers(t *testing.T) {
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprint("A", i)
	}
	for name, numbers := range map[string][]string{"empty": nil, "blank": {"A1", " "}, "too many": many} {
		for _, op := range documentOperations {
			f := newFakeKingdee(t)
			t.Run(op.service+" "+name, func(t *testing.T) {
				requireNotCalled(t, f, op.run(f.client(""), context.Background(), testForm, numbers))
			})
		}
	}
}

var departmentForm = Form{ID: "BD_Department", KeyField: "FDEPTID", NumberField: "FNumber"}

type idOperation struct {
	name, service, field, wanted string
	run                          func(*HTTPClient, context.Context, Form, []string) error
}

var idOperations = []idOperation{
	{"submit", "Submit", "FDocumentStatus", "BC", (*HTTPClient).SubmitIDs},
	{"audit", "Audit", "FDocumentStatus", "C", (*HTTPClient).AuditIDs},
	{"unaudit", "UnAudit", "FDocumentStatus", "AD", (*HTTPClient).UnAuditIDs},
	{"forbid", "ExecuteOperation", "FForbidStatus", "B", (*HTTPClient).Forbid},
	{"enable", "ExecuteOperation", "FForbidStatus", "A", (*HTTPClient).Enable},
}

func TestIDOperationRequests(t *testing.T) {
	opNumbers := map[string]string{"forbid": "Forbid", "enable": "Enable"}
	for _, op := range idOperations {
		t.Run(op.name, func(t *testing.T) {
			f := newFakeKingdee(t)
			f.handlers[op.service] = func(r *http.Request, body map[string]any) string {
				require.Contains(t, r.URL.Path, "DynamicFormService."+op.service+".common.kdsvc")
				want := map[string]any{"formid": "BD_Department", "data": map[string]any{"Ids": "101,102"}}
				if number, special := opNumbers[op.name]; special {
					want["opNumber"] = number
				}
				require.Equal(t, want, body)
				return `{"Result":{"ResponseStatus":{"IsSuccess":true}}}`
			}
			require.NoError(t, op.run(f.client(""), context.Background(), departmentForm, []string{"101", " 102 ", "101"}))
			require.Equal(t, int32(1), f.count(op.service).Load())
			require.Zero(t, f.count("ExecuteBillQuery").Load())
		})
	}
}

func TestOperationIsDoneWhenAlreadyInState(t *testing.T) {
	for _, op := range idOperations {
		for _, reply := range []string{operationReply(12), "HTTP 502"} {
			for _, status := range []string{"A", "B", "C", "D"} {
				f := newFakeKingdee(t)
				f.handlers[op.service] = saved(reply)
				f.handlers["ExecuteBillQuery"] = func(_ *http.Request, body map[string]any) string {
					data := queryData(body)
					require.Equal(t, "FDEPTID,"+op.field, data["FieldKeys"])
					require.Equal(t, "FDEPTID IN (101)", data["FilterString"], "numbers can repeat, IDs cannot")
					return singlePage(body, []any{101, status})
				}
				err := op.run(f.client(""), context.Background(), departmentForm, []string{"101"})
				require.Equal(t, strings.Contains(op.wanted, status), err == nil, "%s %s %s: %v", op.name, reply, status, err)
			}
		}
	}
}

func TestIDOperationKeepsErrorWhenAnIDIsMissing(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteOperation"] = saved(operationReply(12))
	f.handlers["ExecuteBillQuery"] = statusRows([]any{101, "B"})
	err := f.client("").Forbid(context.Background(), departmentForm, []string{"101", "102"})
	require.EqualError(t, err, "remote_error: kingdee BD_Department forbid failed: no")
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
}

func TestIDOperationQuotesTextIDs(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Audit"] = saved(operationReply(12))
	f.handlers["ExecuteBillQuery"] = func(_ *http.Request, body map[string]any) string {
		require.Equal(t, "FDEPTID IN (101,'5f-aB')", queryData(body)["FilterString"])
		return singlePage(body, []any{101, "C"}, []any{"5f-aB", "C"})
	}
	require.NoError(t, f.client("").AuditIDs(context.Background(), departmentForm, []string{"101", "5f-aB"}))
}

func TestOperationIDsAreChecked(t *testing.T) {
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprint(i + 1)
	}
	for name, ids := range map[string][]string{"none": nil, "blank": {"101", " "}, "zero": {"0"}, "list": {"1,2"}, "quote": {"1' OR"}, "too many": many} {
		for _, op := range idOperations {
			f := newFakeKingdee(t)
			t.Run(op.name+" "+name, func(t *testing.T) {
				requireNotCalled(t, f, op.run(f.client(""), context.Background(), departmentForm, ids))
			})
		}
	}
}
