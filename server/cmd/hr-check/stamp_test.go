package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// fakeAccount holds employees and takes updates.
type fakeAccount struct {
	fakeTarget
	updates []kingdee.UpdateRequest
	fail    map[string]error // by Kingdee ID
	locked  bool             // saves succeed without changing the field
}

func (f *fakeAccount) Update(_ context.Context, req kingdee.UpdateRequest) (kingdee.Ref, error) {
	f.updates = append(f.updates, req)
	if err := f.fail[req.ID]; err != nil {
		return kingdee.Ref{}, err
	}
	for _, row := range f.rows[req.Form.ID] {
		if row[0] == req.ID && !f.locked {
			row[len(row)-1] = req.Model[req.Fields[0]]
		}
	}
	return kingdee.Ref{ID: req.ID}, nil
}

func newAccount() *fakeAccount {
	return &fakeAccount{fakeTarget: fakeTarget{rows: map[string][][]any{"BD_Empinfo": {
		{"101", "K1", "00123", "测试甲", "A", "C", ""},
		{"102", "K2", "00124", "测试乙", "A", "C", ""},
		{"103", "K3", "00125", "测试丙", "A", "C", "7"},
	}}}}
}

func stampFields() hr.FieldMap {
	fields := hr.DefaultFields()
	for _, form := range []*hr.FormFields{&fields.Department, &fields.Employee, &fields.Position, &fields.Assignment} {
		form.SourceField = "F_BS_ID"
	}
	return fields
}

func employeeSheet(rows ...stampRow) sheet { return sheet{kind: employeeReport, rows: rows} }

var (
	first  = stampRow{2, "5", "101", "00123", "测试甲"}
	second = stampRow{3, "6", "102", "00124", "测试乙"}
	third  = stampRow{4, "7", "103", "00125", "测试丙"} // has its ID already
)

func runStamp(target stampTarget, s sheet) (string, error) {
	var out bytes.Buffer
	err := stamp(context.Background(), &out, target, stampFields(), s)
	return out.String(), err
}

func TestStampWritesOnlyTheSourceField(t *testing.T) {
	account := newAccount()
	out, err := runStamp(account, employeeSheet(first, second, third))
	require.NoError(t, err, out)
	form := kingdee.Form{ID: "BD_Empinfo", KeyField: "FID", NumberField: "FNumber"}
	require.Equal(t, []kingdee.UpdateRequest{
		{Form: form, ID: "101", Fields: []string{"F_BS_ID"}, Model: map[string]any{"F_BS_ID": "5"}},
		{Form: form, ID: "102", Fields: []string{"F_BS_ID"}, Model: map[string]any{"F_BS_ID": "6"}},
	}, account.updates)
	require.Contains(t, out, "写入 2 条、原来就相同 1 条、金蝶拒绝 0 条")
	require.NotContains(t, out, "测试")
	require.NotContains(t, out, "0012")

	account.updates = nil
	out, err = runStamp(account, employeeSheet(first, second, third))
	require.NoError(t, err)
	require.Empty(t, account.updates, "the second time")
	require.Contains(t, out, "写入 0 条、原来就相同 3 条")
}

func TestStampChecksEverythingFirst(t *testing.T) {
	for problem, bad := range map[string]stampRow{
		"第 9 行：北森 ID 和金蝶内码都要有":               {9, "", "102", "00124", "测试乙"},
		"第 9 行：北森 ID 的格式不对":                  {9, "1.2E+11", "102", "00124", "测试乙"},
		"第 9 行：有多个金蝶内码":                      {9, "6", "102、103", "00124", "测试乙"},
		"第 9 行：北森 ID 与第 2 行相同":               {9, "5", "102", "00124", "测试乙"},
		"第 9 行：金蝶内码与第 2 行相同":                 {9, "6", "101", "00123", "测试甲"},
		"第 9 行：金蝶里没有内码为 999 的员工":             {9, "6", "999", "00124", "测试乙"},
		"第 9 行：金蝶内码 102 现在的编码或名称与文件不同":       {9, "6", "102", "00124", "别人"},
		"第 9 行：金蝶内码 102 现在的编码或名称与文件不同，请重新对照": {9, "6", "102", "124", "测试乙"},
		"第 9 行：金蝶内码 103 已写了另一个北森 ID 7":       {9, "6", "103", "00125", "测试丙"},
		"第 9 行：北森 ID 7 已写在另一条金蝶资料上（内码 103）":  {9, "7", "102", "00124", "测试乙"},
	} {
		account := newAccount()
		_, err := runStamp(account, employeeSheet(first, bad))
		require.ErrorContains(t, err, problem)
		require.ErrorContains(t, err, "没有写入任何资料")
		require.NotContains(t, err.Error(), "测试")
		require.NotContains(t, err.Error(), "别人")
		require.Empty(t, account.updates, problem)
	}
}

func TestStampNeedsTheField(t *testing.T) {
	account := newAccount()
	err := stamp(context.Background(), &bytes.Buffer{}, account, hr.DefaultFields(), employeeSheet(first))
	require.ErrorContains(t, err, "beisenIdField")
	require.Empty(t, account.queries)
}

func TestStampRefusesAnotherAccount(t *testing.T) {
	require.NoError(t, checkAccount("test-account", "test-account"))
	for _, confirmed := range []string{"other", "", "TEST-ACCOUNT"} {
		require.Error(t, checkAccount("test-account", confirmed))
	}
	require.Error(t, checkAccount("", ""))
}

func TestStampContinuesAfterARefusal(t *testing.T) {
	account := newAccount()
	account.fail = map[string]error{"101": transport.WithClass(transport.ClassRejected, errors.New("remote_error: 已审核"))}
	out, err := runStamp(account, employeeSheet(first, second))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "[拒绝] 第 2 行，金蝶内码 101")
	require.Contains(t, out, "写入 1 条、原来就相同 0 条、金蝶拒绝 1 条")
	require.NotContains(t, out, "是否锁定")
}

func TestStampStops(t *testing.T) {
	for name, cause := range map[string]error{
		"connection":     transport.WithClass(transport.ClassConnection, errors.New("offline")),
		"other document": transport.WithClass(transport.ClassRejected, kingdee.ErrOtherDocument), // could create more
	} {
		account := newAccount()
		account.fail = map[string]error{"101": cause}
		out, err := runStamp(account, employeeSheet(first, second))
		require.ErrorIs(t, err, errStepFailed)
		require.Len(t, account.updates, 1, name)
		require.Contains(t, out, "已写入 0 条，后面的没有写")
	}
}

func TestStampNoticesALockedField(t *testing.T) {
	account := newAccount()
	account.locked = true
	out, err := runStamp(account, employeeSheet(first, second))
	require.ErrorIs(t, err, errStepFailed)
	require.Contains(t, out, "有 2 条的北森 ID 没有写进去")
}

func saveFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.csv")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

var employeeHeader = strings.Join(headers[employeeReport], ",")

func TestReadReportSavedByExcel(t *testing.T) {
	want := employeeSheet(first)
	tool := "\uFEFF" + employeeHeader + "\r\n建议对应,5,=\"00123\",测试甲,101,=\"00123\",测试甲,,是\r\n"
	excel := employeeHeader + "\r\n建议对应,5,00123,测试甲,101,00123,测试甲,,是\r\n,,,,,,,,\r\n"
	ansi, err := simplifiedchinese.GB18030.NewEncoder().String(excel)
	require.NoError(t, err)
	for name, content := range map[string]string{
		"as written": strings.ReplaceAll(tool, `="00123"`, `"=""00123"""`), "UTF-8": excel, "code page": ansi, "LF": strings.ReplaceAll(excel, "\r\n", "\n"), "extra columns": strings.ReplaceAll(excel, "\r\n", ",,\r\n"),
	} {
		got, err := readReport(saveFile(t, content))
		require.NoError(t, err, name)
		require.Equal(t, want, got, name)
	}
}

func TestStampTakesConfirmedRowsOnly(t *testing.T) {
	row := func(id, confirmed string) string {
		return "建议对应," + id + ",1,甲,101,1,甲,," + confirmed + "\n"
	}
	got, err := readReport(saveFile(t, employeeHeader+"\n"+row("5", "")+row("6", "是")+row("7", "否")+row("8", " 是 ")))
	require.NoError(t, err)
	require.Equal(t, []stampRow{{3, "6", "101", "1", "甲"}, {5, "8", "101", "1", "甲"}}, got.rows)

	for reason, content := range map[string]string{
		"没有一行":  employeeHeader + "\n" + row("5", ""),
		"第 3 行": employeeHeader + "\n" + row("5", "是") + row("6", "Y"),
		"表头":    strings.Replace(employeeHeader, "备注,", "", 1) + "\n" + row("5", "是"),
		"空的":    "",
		"列数不对":  employeeHeader + "\n" + row("5", "是,多")} {
		_, err := readReport(saveFile(t, content))
		require.ErrorContains(t, err, reason)
	}
	_, err = readReport(t.TempDir())
	require.Error(t, err)
}

// Whatever a report holds must come back unchanged, for every kind of report.
func TestReportRoundTrip(t *testing.T) {
	ids := map[string]string{departmentReport: "11", employeeReport: "5", positionReport: "11:p-1", assignmentReport: "5:11:p-1"}
	for kind, header := range headers {
		for _, value := range []string{"00123", "=1+1", `=A("b")`, "-1", "1-2", "测试,甲", `引"号`, "'x", "=" + strings.Repeat("x", 300), "1234567890123456"} {
			cells := make([]string, len(header))
			for i, column := range header {
				switch column {
				case sourceIDColumn:
					cells[i] = ids[kind]
				case targetIDColumn:
					cells[i], cells[i+1], cells[i+2] = "101", value, value
				case confirmColumn:
					cells[i] = "是"
				}
			}
			dir := t.TempDir()
			require.NoError(t, writeReport(dir, kind, header, [][]string{cells}))
			got, err := readReport(filepath.Join(dir, kind))
			require.NoError(t, err)
			require.Equal(t, sheet{kind: kind, rows: []stampRow{{2, ids[kind], "101", value, value}}}, got)
			require.True(t, sourceIDPatterns[kind].MatchString(ids[kind]))
		}
	}
}
