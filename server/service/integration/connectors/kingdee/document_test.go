package kingdee

import (
	"context"
	"net/http"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
)

var testForm = Form{ID: "BD_X", KeyField: "FXID", NumberField: "FNumber"}

// lookups answers successive ExecuteBillQuery calls with the given replies and
// repeats the last one.
func lookups(replies ...string) func(*http.Request, map[string]any) string {
	n := 0
	return func(*http.Request, map[string]any) string {
		reply := replies[min(n, len(replies)-1)]
		n++
		return reply
	}
}

func saved(reply string) func(*http.Request, map[string]any) string {
	return func(*http.Request, map[string]any) string { return reply }
}

func createRequest() CreateRequest {
	return CreateRequest{Form: testForm, ExternalField: "F_ABC_No", ExternalNo: " E-1 ", Model: map[string]any{"FName": "n"}}
}

const savedReply = `{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":9,"Number":"X9"}}`

func requireNotCalled(t *testing.T, f *fakeKingdee, err error) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	require.Contains(t, err.Error(), "configuration_error:")
	require.Zero(t, f.logins.Load())
}

func TestFindByExternalNoUsesFormFields(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "BD_X", data["FormId"])
		require.Equal(t, "FXID,FNumber,F_ABC_No", data["FieldKeys"])
		require.Equal(t, "F_ABC_No = 'A''1'", data["FilterString"])
		require.Equal(t, float64(10), data["Limit"])
		return rows([]any{9, "X9", "A'1"})
	}
	got, err := f.client("").FindByExternalNo(context.Background(), testForm, "F_ABC_No", "A'1")
	require.NoError(t, err)
	require.Equal(t, &Ref{ID: "9", Number: "X9"}, got)
}

func TestFindByExternalNoDefaultsToBillFields(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "FID,FBillNo,F_ABC_No", queryData(body)["FieldKeys"])
		return `[]`
	}
	got, err := f.client("").FindByExternalNo(context.Background(), Form{ID: "SAL_SaleOrder"}, "F_ABC_No", "A1")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestFindByExternalNoRequiresExactMatch(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = saved(rows([]any{1, "X1", "AB1"}, []any{2, "X2", "ab1 "}))
	got, err := f.client("").FindByExternalNo(context.Background(), testForm, "F_ABC_No", "ab1")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestFindByExternalNoRejectsDuplicates(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(
		rows([]any{1, "X1", "A1"}, []any{2, "X2", "A1"}),
		rows([]any{1, "X1", "A1"}, []any{1, "X1", "A1"}),
	)
	c := f.client("")
	_, err := c.FindByExternalNo(context.Background(), testForm, "F_ABC_No", "A1")
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	require.Contains(t, err.Error(), "X1")
	require.Contains(t, err.Error(), "X2")

	got, err := c.FindByExternalNo(context.Background(), testForm, "F_ABC_No", "A1")
	require.NoError(t, err)
	require.Equal(t, &Ref{ID: "1", Number: "X1"}, got)
}

func TestCreateReturnsExistingWithoutSaving(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(rows([]any{9, "X9", "E-1"}))
	f.handlers["Save"] = saved(savedReply)
	ref, created, err := f.client("").Create(context.Background(), createRequest())
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, Ref{ID: "9", Number: "X9"}, ref)
	require.Zero(t, f.count("Save").Load())
}

func TestCreateSendsSafeDefaults(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(`[]`)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "BD_X", body["formid"])
		require.Equal(t, map[string]any{
			"IsDeleteEntry":         false,
			"IsAutoSubmitAndAudit":  false,
			"IsVerifyBaseDataField": true,
			"ValidateFlag":          true,
			"Model":                 map[string]any{"FXID": "0", "F_ABC_No": "E-1", "FName": "n"},
		}, body["data"])
		return savedReply
	}
	req := createRequest()
	ref, created, err := f.client("").Create(context.Background(), req)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, Ref{ID: "9", Number: "X9"}, ref)
	require.Equal(t, map[string]any{"FName": "n"}, req.Model)
	require.Equal(t, int32(1), f.count("ExecuteBillQuery").Load())
}

func TestCreateRecoversWhenReplyIsLost(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(`[]`, rows([]any{9, "X9", "E-1"}))
	f.handlers["Save"] = saved("HTTP 502")
	ref, created, err := f.client("").Create(context.Background(), createRequest())
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, Ref{ID: "9", Number: "X9"}, ref)
	require.Equal(t, int32(1), f.count("Save").Load())
}

func TestCreateReportsUnknownWhenNotFoundAfterLostReply(t *testing.T) {
	for name, second := range map[string]string{"not found": `[]`, "lookup fails": "HTTP 500"} {
		f := newFakeKingdee(t)
		f.handlers["ExecuteBillQuery"] = lookups(`[]`, second)
		f.handlers["Save"] = saved("HTTP 502")
		_, created, err := f.client("").Create(context.Background(), createRequest())
		require.Equal(t, transport.ClassUnknown, transport.ClassOf(err), name)
		require.False(t, created, name)
		require.Equal(t, int32(1), f.count("Save").Load(), name)
	}
}

func TestCreateCanceledDuringSaveIsUnknown(t *testing.T) {
	f := newFakeKingdee(t)
	ctx, cancel := context.WithCancel(context.Background())
	f.handlers["ExecuteBillQuery"] = lookups(`[]`)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		cancel()
		<-r.Context().Done()
		return savedReply
	}
	_, _, err := f.client("").Create(ctx, createRequest())
	require.Equal(t, transport.ClassUnknown, transport.ClassOf(err))
}

func TestCreateLooksUpMissingNumber(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(`[]`, rows([]any{9, "X9", "E-1"}))
	f.handlers["Save"] = saved(`{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":9,"Number":""}}`)
	ref, created, err := f.client("").Create(context.Background(), createRequest())
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, Ref{ID: "9", Number: "X9"}, ref)
}

func TestCreateRejectedDoesNotLookUpAgain(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = lookups(`[]`)
	f.handlers["Save"] = saved(`{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":11,"Errors":[{"Message":"客户不存在"}]}}}`)
	_, _, err := f.client("").Create(context.Background(), createRequest())
	require.EqualError(t, err, "remote_error: kingdee BD_X save failed: 客户不存在")
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	require.Equal(t, 11, transport.CodeOf(err))
	require.Equal(t, int32(1), f.count("ExecuteBillQuery").Load())
}

func TestCreateValidatesInput(t *testing.T) {
	for name, change := range map[string]func(*CreateRequest){
		"blank external no":    func(r *CreateRequest) { r.ExternalNo = "  " },
		"bad external field":   func(r *CreateRequest) { r.ExternalField = "FNo = '' OR 1" },
		"no form":              func(r *CreateRequest) { r.Form.ID = "" },
		"bad key field":        func(r *CreateRequest) { r.Form.KeyField = "ID;" },
		"model has key":        func(r *CreateRequest) { r.Model = map[string]any{"FXID": "5"} },
		"model has key casing": func(r *CreateRequest) { r.Model = map[string]any{"fxid": "5"} },
		"model has external":   func(r *CreateRequest) { r.Model = map[string]any{"F_ABC_No": "other"} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeKingdee(t)
			req := createRequest()
			change(&req)
			_, _, err := f.client("").Create(context.Background(), req)
			requireNotCalled(t, f, err)
		})
	}
}

func updateRequest() UpdateRequest {
	return UpdateRequest{Form: testForm, ID: "9", Fields: []string{"FName"}, Model: map[string]any{"FName": "new"}}
}

func TestUpdateSendsOnlyListedFields(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, map[string]any{
			"NeedUpDateFields":      []any{"FName"},
			"IsDeleteEntry":         false,
			"IsAutoSubmitAndAudit":  false,
			"IsVerifyBaseDataField": true,
			"ValidateFlag":          true,
			"Model":                 map[string]any{"FXID": "9", "FName": "new"},
		}, body["data"])
		return savedReply
	}
	req := updateRequest()
	ref, err := f.client("").Update(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, Ref{ID: "9", Number: "X9"}, ref)
	require.Equal(t, map[string]any{"FName": "new"}, req.Model)
}

func TestUpdateValidatesInput(t *testing.T) {
	for name, change := range map[string]func(*UpdateRequest){
		"empty id":          func(r *UpdateRequest) { r.ID = "" },
		"zero id":           func(r *UpdateRequest) { r.ID = "0" },
		"padded zero id":    func(r *UpdateRequest) { r.ID = " 0 " },
		"no fields":         func(r *UpdateRequest) { r.Fields = nil },
		"unlisted field":    func(r *UpdateRequest) { r.Model["FNote"] = "x" },
		"number in model":   func(r *UpdateRequest) { r.Model["FNumber"] = "x"; r.Fields = append(r.Fields, "FNumber") },
		"number in fields":  func(r *UpdateRequest) { r.Fields = append(r.Fields, "FNumber") },
		"number any casing": func(r *UpdateRequest) { r.Model["FNUMBER"] = "x"; r.Fields = append(r.Fields, "FNUMBER") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeKingdee(t)
			req := updateRequest()
			change(&req)
			_, err := f.client("").Update(context.Background(), req)
			requireNotCalled(t, f, err)
		})
	}
}

func TestUpdateSucceedsWithoutReturnedNumber(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = saved(`{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":9}}`)
	ref, err := f.client("").Update(context.Background(), updateRequest())
	require.NoError(t, err)
	require.Equal(t, Ref{ID: "9"}, ref)
}

// A lookup that cannot be read must never count as "not found": Create would
// save a second document.
func TestCreateDoesNotSaveAfterUnreadableLookup(t *testing.T) {
	status := func(s string) string { return `[[{"Result":{"ResponseStatus":` + s + `}}]]` }
	nearMatches := make([][]any, externalNoLookupLimit)
	for i := range nearMatches {
		nearMatches[i] = []any{i + 1, "X", "e-1"}
	}
	for name, tc := range map[string]struct {
		reply string
		class transport.Class
	}{
		"text code":         {status(`{"IsSuccess":false,"MsgCode":"E01"}`), transport.ClassRejected},
		"blank code":        {status(`{"IsSuccess":false,"MsgCode":" "}`), transport.ClassRejected},
		"errors not a list": {status(`{"IsSuccess":false,"MsgCode":4,"Errors":"boom"}`), transport.ClassTransient},
		"null status":       {status(`null`), transport.ClassTransient},
		"text row":          {`[["boom"]]`, transport.ClassTransient},
		"null":              {`null`, transport.ClassTransient},
		"only near matches": {rows(nearMatches...), transport.ClassRejected},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeKingdee(t)
			f.handlers["ExecuteBillQuery"] = saved(tc.reply)
			f.handlers["Save"] = saved(savedReply)
			_, _, err := f.client("").Create(context.Background(), createRequest())
			require.Equal(t, tc.class, transport.ClassOf(err))
			require.Zero(t, f.count("Save").Load())
		})
	}
}

func TestUpdateReportsDifferentDocument(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = saved(`{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":777,"Number":"X777"}}`)
	_, err := f.client("").Update(context.Background(), updateRequest())
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	require.ErrorContains(t, err, "777")
	require.ErrorContains(t, err, "9")
}
