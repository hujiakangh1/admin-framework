package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// stampRow is one confirmed line of a report.
type stampRow struct {
	line                       int
	sourceID, id, number, name string
}

// sheet is what --stamp takes from a report.
type sheet struct {
	kind string // the report's file name
	rows []stampRow
}

const maxReportSize = 50 << 20

// sourceIDPatterns also catch IDs that Excel has turned into 1.2E+11.
var sourceIDPatterns = map[string]*regexp.Regexp{
	departmentReport: regexp.MustCompile(`^[0-9]+$`),
	employeeReport:   regexp.MustCompile(`^[0-9]+$`),
	positionReport:   regexp.MustCompile(`^[0-9]+:[^:\s]+$`),
	assignmentReport: regexp.MustCompile(`^[0-9]+:[0-9]+:[^:\s]+$`),
}

var kindNames = map[string]string{departmentReport: "部门", employeeReport: "员工", positionReport: "岗位", assignmentReport: "任岗"}

// readReport reads the confirmed rows of a report, also after Excel has saved
// it. The columns tell which report it is, not the file's name.
func readReport(path string) (sheet, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return sheet{}, errors.New("文件打不开")
	}
	if info.Size() > maxReportSize {
		return sheet{}, errors.New("文件太大")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return sheet{}, errors.New("文件打不开")
	}
	content = bytes.TrimPrefix(content, []byte("\uFEFF"))
	if !utf8.Valid(content) { // Excel saves "CSV" in the Chinese code page
		if content, err = simplifiedchinese.GB18030.NewDecoder().Bytes(content); err != nil || bytes.ContainsRune(content, utf8.RuneError) {
			return sheet{}, errors.New("文字编码不正确，请在 Excel 里另存为“CSV UTF-8”")
		}
	}
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return sheet{}, errors.New("不是 CSV 文件，或内容是空的")
	}
	var s sheet
	for kind, columns := range headers {
		if slices.Equal(trimmed(header), columns) {
			s.kind = kind
		}
	}
	if s.kind == "" {
		return sheet{}, errors.New("表头与 --compare 生成的部门、岗位、员工、任岗文件都不同，请不要增删或移动列")
	}
	columns := headers[s.kind]
	at := slices.Index(columns, targetIDColumn) // followed by number and name
	var problems []string
	for {
		cells, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return sheet{}, errors.New("CSV 格式不正确，请重新导出")
		}
		line, _ := reader.FieldPos(0)
		cells = trimmed(cells)
		if len(cells) == 0 {
			continue
		}
		if len(cells) > len(columns) {
			problems = append(problems, fmt.Sprintf("第 %d 行：列数不对", line))
			continue
		}
		cells = append(cells, make([]string, len(columns)-len(cells))...)
		switch cells[len(columns)-1] {
		case "是":
			s.rows = append(s.rows, stampRow{line: line, sourceID: cells[1], id: cells[at], number: cells[at+1], name: cells[at+2]})
		case "", "否":
		default:
			problems = append(problems, fmt.Sprintf("第 %d 行：“%s”列只能填“是”“否”或不填", line, confirmColumn))
		}
	}
	if len(problems) > 0 {
		return sheet{}, listed(problems)
	}
	if len(s.rows) == 0 {
		return sheet{}, fmt.Errorf("没有一行的“%s”列填了“是”", confirmColumn)
	}
	return s, nil
}

// trimmed restores the cells and drops empty ones at the end.
func trimmed(cells []string) []string {
	values := make([]string, len(cells))
	for i, cell := range cells {
		values[i] = strings.TrimSpace(plainCell(cell))
	}
	for len(values) > 0 && values[len(values)-1] == "" {
		values = values[:len(values)-1]
	}
	return values
}

// plainCell undoes excelCell.
func plainCell(cell string) string {
	if inner, ok := strings.CutPrefix(cell, `="`); ok && strings.HasSuffix(inner, `"`) {
		return strings.ReplaceAll(strings.TrimSuffix(inner, `"`), `""`, `"`)
	}
	if long, ok := strings.CutPrefix(cell, "'"); ok && utf8.RuneCountInString(long) > maxFormulaText {
		return long
	}
	return cell
}

const shownProblems = 50

func listed(problems []string) error {
	text := strings.Join(problems[:min(len(problems), shownProblems)], "\n")
	if more := len(problems) - shownProblems; more > 0 {
		text += fmt.Sprintf("\n……还有 %d 处", more)
	}
	return fmt.Errorf("文件有 %d 处要改，没有写入任何资料：\n%s", len(problems), text)
}

// stampTarget is what stamp needs of the Kingdee client.
type stampTarget interface {
	hr.Querier
	Update(ctx context.Context, req kingdee.UpdateRequest) (kingdee.Ref, error)
}

func (s sheet) form(fields hr.FieldMap) hr.FormFields {
	switch s.kind {
	case departmentReport:
		return fields.Department
	case employeeReport:
		return fields.Employee
	case positionReport:
		return fields.Position
	default:
		return fields.Assignment
	}
}

// stamp writes the confirmed Beisen IDs into Kingdee and nothing else. It
// checks the whole file against Kingdee first and writes all of it or, when
// anything is wrong, nothing.
func stamp(ctx context.Context, out io.Writer, target stampTarget, fields hr.FieldMap, s sheet) error {
	form, kind := s.form(fields), kindNames[s.kind]
	if form.SourceField == "" {
		return publicError{errors.New("金蝶连接没有填“北森 ID 字段”（beisenIdField）")}
	}
	load := func() (map[string]hr.Item, []hr.Item, error) {
		items, err := hr.Load(ctx, target, form, "")
		if err != nil {
			fmt.Fprintf(out, "[失败] 读取金蝶%s：%s：%v\n", kind, classText(err), err)
			return nil, nil, errStepFailed
		}
		byID := make(map[string]hr.Item, len(items))
		for _, item := range items {
			byID[item.ID] = item
		}
		return byID, items, nil
	}
	byID, items, err := load()
	if err != nil {
		return err
	}
	if problems := s.check(byID, items); len(problems) > 0 {
		return publicError{listed(problems)}
	}

	written, same, refusals := 0, 0, 0
	for _, row := range s.rows {
		if byID[row.id].SourceID == row.sourceID {
			same++
			continue
		}
		_, err := target.Update(ctx, kingdee.UpdateRequest{
			Form: kingdee.Form{ID: form.Form, KeyField: form.KeyField, NumberField: form.NumberField},
			ID:   row.id, Fields: []string{form.SourceField}, Model: map[string]any{form.SourceField: row.sourceID},
		})
		switch {
		case err == nil:
			written++
		case transport.ClassOf(err) == transport.ClassRejected && !errors.Is(err, kingdee.ErrOtherDocument):
			refusals++
			fmt.Fprintf(out, "[拒绝] 第 %d 行，金蝶内码 %s：%v\n", row.line, row.id, err)
		default:
			fmt.Fprintf(out, "[停止] 第 %d 行，金蝶内码 %s：%s：%v\n", row.line, row.id, classText(err), err)
			fmt.Fprintf(out, "%s：已写入 %d 条，后面的没有写。排除问题后可以用同一个文件再运行\n", kind, written)
			return errStepFailed
		}
	}
	fmt.Fprintf(out, "%s：写入 %d 条、原来就相同 %d 条、金蝶拒绝 %d 条\n", kind, written, same, refusals)

	// Kingdee can accept a save and still leave a field out, e.g. a locked one.
	if byID, _, err = load(); err != nil {
		return err
	}
	lost := 0
	for _, row := range s.rows {
		if byID[row.id].SourceID != row.sourceID {
			lost++
		}
	}
	if lost > refusals {
		fmt.Fprintf(out, "[失败] 重新读取后，有 %d 条的北森 ID 没有写进去，请检查金蝶字段是否锁定\n", lost-refusals)
	}
	if lost > 0 {
		return errStepFailed
	}
	fmt.Fprintln(out, "已重新读取核对，全部一致")
	return nil
}

// check lists what is wrong with the rows, by line and without names.
func (s sheet) check(byID map[string]hr.Item, items []hr.Item) (problems []string) {
	owner := map[string]string{} // Kingdee ID by Beisen ID
	for _, item := range items {
		if item.SourceID != "" {
			owner[item.SourceID] = item.ID
		}
	}
	sourceLine, targetLine := map[string]int{}, map[string]int{}
	for _, row := range s.rows {
		add := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("第 %d 行：", row.line)+fmt.Sprintf(format, args...))
		}
		if row.sourceID == "" || row.id == "" {
			add("北森 ID 和金蝶内码都要有")
			continue
		}
		if !sourceIDPatterns[s.kind].MatchString(row.sourceID) {
			add("北森 ID 的格式不对，可能被 Excel 改过")
			continue
		}
		if strings.ContainsAny(row.id, "、,， ") {
			add("有多个金蝶内码，请只留一个")
			continue
		}
		if first := sourceLine[row.sourceID]; first != 0 {
			add("北森 ID 与第 %d 行相同", first)
		}
		if first := targetLine[row.id]; first != 0 {
			add("金蝶内码与第 %d 行相同", first)
		}
		sourceLine[row.sourceID], targetLine[row.id] = cmp.Or(sourceLine[row.sourceID], row.line), cmp.Or(targetLine[row.id], row.line)

		item, found := byID[row.id]
		if !found {
			add("金蝶里没有内码为 %s 的%s", row.id, kindNames[s.kind])
			continue
		}
		number := item.Number
		if s.kind == employeeReport {
			number = cmp.Or(item.StaffNumber, item.Number)
		}
		if strings.TrimSpace(number) != row.number || strings.TrimSpace(item.Name) != row.name {
			add("金蝶内码 %s 现在的编码或名称与文件不同，请重新对照", row.id)
		}
		if item.SourceID != "" && item.SourceID != row.sourceID {
			add("金蝶内码 %s 已写了另一个北森 ID %s", row.id, item.SourceID)
		}
		if other := owner[row.sourceID]; other != "" && other != row.id {
			add("北森 ID %s 已写在另一条金蝶资料上（内码 %s）", row.sourceID, other)
		}
	}
	return problems
}
