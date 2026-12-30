package standardcost

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// MaxFileSize is the largest file that can be uploaded.
	MaxFileSize = 10 << 20

	maxUnzipped  = 200 << 20
	maxProducts  = 5000
	maxMaterials = 50000
	maxProblems  = 20
	maxNumber    = 1e10

	textFormat = 49 // the number format "@" of Excel

	sheetNotes     = "说明"
	sheetProducts  = "产品"
	sheetMaterials = "材料"
)

var (
	productColumns  = []string{"产品编码", "产品名称", "完工数量", "单位标准工时", "标准人工费率", "标准制造费率", "实际工时", "实际人工金额", "实际制造费用"}
	materialColumns = []string{"产品编码", "物料编码", "物料名称", "单位", "单位标准用量", "标准单价", "实际用量", "实际金额"}
)

// sheet reads one sheet by the titles of its columns and gathers what is wrong.
type sheet struct {
	name     string
	rows     [][]string
	columns  map[string]int
	problems *[]string
}

func (s *sheet) problem(row int, format string, args ...any) {
	*s.problems = append(*s.problems, fmt.Sprintf("“%s”第 %d 行：%s", s.name, row, fmt.Sprintf(format, args...)))
}

func openSheet(file *excelize.File, name string, columns []string, limit int, problems *[]string) (*sheet, error) {
	rows, err := file.GetRows(name, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, invalid("文件里没有“%s”表，请使用下载的模板", name)
	}
	s := &sheet{name: name, rows: rows, columns: map[string]int{}, problems: problems}
	if len(rows) > 0 {
		for i, title := range rows[0] {
			title = strings.TrimSpace(title)
			if _, seen := s.columns[title]; !seen {
				s.columns[title] = i
			}
		}
	}
	var missing []string
	for _, title := range columns {
		if _, found := s.columns[title]; !found {
			missing = append(missing, title)
		}
	}
	if len(missing) > 0 {
		return nil, invalid("“%s”表缺少这些列：%s", name, strings.Join(missing, "、"))
	}
	if len(rows)-1 > limit {
		return nil, invalid("“%s”表最多 %d 行", name, limit)
	}
	return s, nil
}

func (s *sheet) cell(row int, title string) string {
	cells := s.rows[row]
	if i := s.columns[title]; i < len(cells) {
		return strings.TrimSpace(cells[i])
	}
	return ""
}

func (s *sheet) blank(row int) bool {
	return strings.TrimSpace(strings.Join(s.rows[row], "")) == ""
}

func (s *sheet) text(row int, title string, limit int, required bool) string {
	value := s.cell(row, title)
	switch {
	case required && value == "":
		s.problem(row+1, "%s没有填", title)
	case utf8.RuneCountInString(value) > limit:
		s.problem(row+1, "%s最多 %d 个字", title, limit)
	}
	return value
}

// number does not take an empty cell for 0.
func (s *sheet) number(row int, title string, negative bool) float64 {
	raw := s.cell(row, title)
	if raw == "" {
		s.problem(row+1, "%s没有填，没有时请填 0", title)
		return 0
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(raw, ",", ""), 64)
	switch {
	case err != nil || math.IsNaN(value):
		s.problem(row+1, "%s不是数字", title)
		return 0
	case math.Abs(value) > maxNumber:
		s.problem(row+1, "%s太大", title)
		return 0
	case value < 0 && !negative:
		s.problem(row+1, "%s不能是负数", title)
		return 0
	}
	return round6(value)
}

type parsed struct {
	product   model.Product
	materials []model.Material
}

// monthText also reads a month that Excel has turned into a date. Dates are
// days since 1900; only those from 2009 to 2064 count.
func monthText(raw string) string {
	raw = strings.TrimSpace(raw)
	if days, err := strconv.ParseFloat(raw, 64); err == nil && days > 40000 && days < 60000 {
		if date, err := excelize.ExcelDateToTime(days, false); err == nil {
			return date.Format(monthLayout)
		}
	}
	return raw
}

func parse(data []byte, month string) ([]parsed, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped})
	if err != nil {
		return nil, invalid("文件打不开，请上传 .xlsx 文件，并且不要设置打开密码")
	}
	defer file.Close()
	inFile, err := file.GetCellValue(sheetNotes, "B1", excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, invalid("文件里没有“%s”表，请使用下载的模板", sheetNotes)
	}
	if inFile = monthText(inFile); inFile != month {
		return nil, invalid("文件“%s”表 B1 的月份是“%s”，与选择的 %s 不同", sheetNotes, inFile, month)
	}

	var problems []string
	products, err := openSheet(file, sheetProducts, productColumns, maxProducts, &problems)
	if err != nil {
		return nil, err
	}
	materials, err := openSheet(file, sheetMaterials, materialColumns, maxMaterials, &problems)
	if err != nil {
		return nil, err
	}

	var result []parsed
	index, firstRow := map[string]int{}, map[string]int{}
	for row := 1; row < len(products.rows); row++ {
		if products.blank(row) {
			continue
		}
		p := model.Product{
			Month: month, Code: products.text(row, "产品编码", 100, true), Name: products.text(row, "产品名称", 255, true),
			Output: products.number(row, "完工数量", false), UnitHours: products.number(row, "单位标准工时", false),
			LaborRate: products.number(row, "标准人工费率", false), OverheadRate: products.number(row, "标准制造费率", false),
			ActualHours: products.number(row, "实际工时", true),
			ActualLabor: toCents(products.number(row, "实际人工金额", true)), ActualOverhead: toCents(products.number(row, "实际制造费用", true)),
		}
		if p.Output == 0 && products.cell(row, "完工数量") != "" {
			products.problem(row+1, "完工数量要是大于 0 的数，没有完工的产品不要填")
		}
		if p.Code == "" {
			continue
		}
		if first, seen := firstRow[p.Code]; seen {
			products.problem(row+1, "产品 %s 与第 %d 行重复", p.Code, first)
			continue
		}
		index[p.Code], firstRow[p.Code] = len(result), row+1
		result = append(result, parsed{product: p})
	}

	type pair struct{ product, material string }
	seen := map[pair]int{}
	for row := 1; row < len(materials.rows); row++ {
		if materials.blank(row) {
			continue
		}
		code := materials.text(row, "产品编码", 100, true)
		m := model.Material{
			Month: month, Code: materials.text(row, "物料编码", 100, true), Name: materials.text(row, "物料名称", 255, true), Unit: materials.text(row, "单位", 32, false),
			UnitUsage: materials.number(row, "单位标准用量", false), StdPrice: materials.number(row, "标准单价", false),
			ActualQty: materials.number(row, "实际用量", true), Actual: toCents(materials.number(row, "实际金额", true)),
		}
		if code == "" || m.Code == "" {
			continue
		}
		i, found := index[code]
		if !found {
			materials.problem(row+1, "产品 %s 不在“产品”表里", code)
			continue
		}
		if first, repeated := seen[pair{code, m.Code}]; repeated {
			materials.problem(row+1, "产品 %s 的物料 %s 与第 %d 行重复，请合并成一行", code, m.Code, first)
			continue
		}
		seen[pair{code, m.Code}] = row + 1
		result[i].materials = append(result[i].materials, m)
	}
	for _, one := range result {
		if len(one.materials) == 0 {
			products.problem(firstRow[one.product.Code], "产品 %s 在“材料”表里没有数据", one.product.Code)
		}
	}
	for i := range result {
		if !calculate(&result[i]) {
			products.problem(firstRow[result[i].product.Code], "产品 %s 算出的金额太大，请检查数量和单价", result[i].product.Code)
		}
	}

	if len(result) == 0 && len(problems) == 0 {
		return nil, invalid("“%s”表里没有数据", sheetProducts)
	}
	if len(problems) > 0 {
		more := ""
		if len(problems) > maxProblems {
			more = fmt.Sprintf("\n……共 %d 处", len(problems))
			problems = problems[:maxProblems]
		}
		return nil, invalid("文件没有保存，请改好后重新上传：\n%s%s", strings.Join(problems, "\n"), more)
	}
	return result, nil
}

// calculate splits the differences. What is not quantity is price, so the
// parts always add up to the whole, to the cent. It reports whether all
// amounts are of a sensible size.
func calculate(one *parsed) bool {
	const limit = 1e13 // yuan; far from what the cents can hold
	p, fits := &one.product, true
	cents := func(amount float64) int64 {
		if math.Abs(amount) > limit {
			fits = false
			return 0
		}
		return toCents(amount)
	}
	for i := range one.materials {
		m := &one.materials[i]
		stdQty := m.UnitUsage * p.Output
		m.Std = cents(stdQty * m.StdPrice)
		m.Usage = cents((m.ActualQty - stdQty) * m.StdPrice)
		m.Price = m.Actual - m.Std - m.Usage
		p.StdMaterial += m.Std
		p.ActualMaterial += m.Actual
		p.MaterialUsage += m.Usage
		p.MaterialPrice += m.Price
	}
	hours := p.UnitHours * p.Output
	p.StdLabor = cents(hours * p.LaborRate)
	p.LaborUsage = cents((p.ActualHours - hours) * p.LaborRate)
	p.LaborRateDiff = p.ActualLabor - p.StdLabor - p.LaborUsage
	p.StdOverhead = cents(hours * p.OverheadRate)
	p.Overhead = p.ActualOverhead - p.StdOverhead
	// The sum of the materials of one product can be large as well.
	return fits && math.Abs(float64(p.StdMaterial)) < limit*100 && math.Abs(float64(p.MaterialUsage)) < limit*100
}

// Import replaces the data of a month, or changes nothing.
func (s *Service) Import(month, fileName string, content io.Reader, operator uint) error {
	if err := s.checkEnded(month); err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(content, MaxFileSize+1))
	if err != nil {
		return err
	}
	if len(data) > MaxFileSize {
		return invalid("文件最大 10 MB")
	}
	rows, err := parse(data, month)
	if err != nil {
		return err
	}
	name := []rune(filepath.Base(fileName))
	return s.write(func(tx *gorm.DB, limits model.Setting) error {
		var closed int64
		if err := tx.Model(&model.Month{}).Where("month = ? AND closed_at IS NOT NULL", month).Count(&closed).Error; err != nil {
			return err
		}
		if closed > 0 {
			return errClosed(month)
		}
		for _, table := range []any{&model.Product{}, &model.Material{}} {
			if err := tx.Where("month = ?", month).Delete(table).Error; err != nil {
				return err
			}
		}
		products := make([]model.Product, len(rows))
		for i := range rows {
			products[i] = rows[i].product
		}
		if err := tx.CreateInBatches(&products, 200).Error; err != nil {
			return err
		}
		var materials []model.Material
		for i, one := range rows {
			for _, m := range one.materials {
				m.ProductID = products[i].ID
				materials = append(materials, m)
			}
		}
		if err := tx.CreateInBatches(&materials, 500).Error; err != nil {
			return err
		}
		row := model.Month{Month: month, FileName: string(name[:min(len(name), 255)]), Percent: limits.Percent, MinCents: limits.MinCents, ImportedBy: operator, ImportedAt: s.now()}
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
			return err
		}
		return count(tx, row)
	})
}

type table struct {
	name string
	rows [][]any
}

// workbook writes texts as texts, so none of them can become a formula.
func workbook(tables []table) ([]byte, error) {
	file := excelize.NewFile()
	defer file.Close()
	for i, t := range tables {
		if i == 0 {
			if err := file.SetSheetName("Sheet1", t.name); err != nil {
				return nil, err
			}
		} else if _, err := file.NewSheet(t.name); err != nil {
			return nil, err
		}
		// The stream keeps large tables out of the memory. Widths come first.
		writer, err := file.NewStreamWriter(t.name)
		if err != nil {
			return nil, err
		}
		if err := writer.SetColWidth(1, 20, 16); err != nil {
			return nil, err
		}
		for row := range t.rows {
			cell, err := excelize.CoordinatesToCellName(1, row+1)
			if err != nil {
				return nil, err
			}
			if err := writer.SetRow(cell, t.rows[row]); err != nil {
				return nil, err
			}
		}
		if err := writer.Flush(); err != nil {
			return nil, err
		}
	}
	var buffer bytes.Buffer
	err := file.Write(&buffer)
	return buffer.Bytes(), err
}

// emptyWorkbook sets the month and the codes to text, or Excel would change
// them when they are typed in. The stream of workbook cannot style columns, and
// a file that it wrote is not valid any more after opening and saving it here.
func emptyWorkbook(notes [][]any) ([]byte, error) {
	file := excelize.NewFile()
	defer file.Close()
	text, err := file.NewStyle(&excelize.Style{NumFmt: textFormat})
	if err != nil {
		return nil, err
	}
	steps := []func() error{
		func() error { return file.SetSheetName("Sheet1", sheetNotes) },
		func() error { return file.SetColWidth(sheetNotes, "A", "B", 16) },
		func() error { return file.SetCellStyle(sheetNotes, "B1", "B1", text) },
	}
	for i := range notes {
		steps = append(steps, func() error { return file.SetSheetRow(sheetNotes, fmt.Sprintf("A%d", i+1), &notes[i]) })
	}
	for _, one := range []struct {
		sheet, codes string
		columns      []string
	}{{sheetProducts, "A", productColumns}, {sheetMaterials, "A:B", materialColumns}} {
		steps = append(steps,
			func() error { _, err := file.NewSheet(one.sheet); return err },
			func() error { return file.SetColWidth(one.sheet, "A", "I", 16) },
			func() error { return file.SetColStyle(one.sheet, one.codes, text) },
			func() error { return file.SetSheetRow(one.sheet, "A1", &one.columns) },
		)
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	var buffer bytes.Buffer
	err = file.Write(&buffer)
	return buffer.Bytes(), err
}

// Template is the empty file for a month.
func (s *Service) Template(month string) ([]byte, string, error) {
	if err := s.checkEnded(month); err != nil {
		return nil, "", err
	}
	notes := [][]any{{"月份", month}, {}}
	for _, line := range []string{
		"请从金蝶导出当月数据，填进“产品”和“材料”两张表。不要改月份、表名和标题；可以加列，多出的列不会读取。",
		"“产品”表：每个当月有完工的产品一行。没有完工的产品不要填。",
		"“材料”表：每个产品的每种物料一行。同一产品的同一物料要合并成一行。",
		"实际用量、实际金额、实际工时、实际人工、实际制造费用：都填当月完工产品的合计，不含在制品。",
		"单位标准用量、单位标准工时：生产一件产品的标准，含标准损耗。",
		"标准单价、标准费率：用年度标准，全年不变。费率都是每小时多少元。金额都不含税。",
		"半成品：作为上层产品的一行材料，标准单价填它的标准成本。",
		"委外加工费：也作为一行材料，用量填加工数量，单价填加工单价。",
		"标准里没有、实际用了的物料：单位标准用量填 0，标准单价照填。标准里有、实际没用的：实际用量和实际金额填 0。",
		"编码列已设成文本格式。粘贴时请选“只粘贴值”，否则开头的 0 会丢失。没有的数字填 0，不要空着。",
	} {
		notes = append(notes, []any{line})
	}
	data, err := emptyWorkbook(notes)
	return data, "标准成本对比模板-" + month + ".xlsx", err
}

var itemLabels = map[string][2]string{
	model.ItemMaterialUsage: {"材料用量", "生产"},
	model.ItemMaterialPrice: {"材料价格", "采购"},
	model.ItemLaborUsage:    {"人工效率", "生产"},
	model.ItemLaborRate:     {"人工费率", "人事、财务"},
	model.ItemOverhead:      {"制造费用", "财务"},
}

// Export writes the results of a month for finance.
func (s *Service) Export(month string) ([]byte, string, error) {
	view, err := s.Month(month)
	if err != nil {
		return nil, "", err
	}
	if view.ImportedAt == nil {
		return nil, "", invalid("%s 还没有上传数据", month)
	}
	summary := [][]any{{"产品编码", "产品名称", "完工数量", "标准成本", "实际成本", "总差异", "材料用量", "材料价格", "人工效率", "人工费率", "制造费用"}}
	line := func(code, name string, output any, standard, actual, amount float64, items []Item) {
		row := []any{code, name, output, standard, actual, amount}
		for _, item := range items {
			row = append(row, item.Amount)
		}
		summary = append(summary, row)
	}
	reasons := [][]any{{"产品编码", "产品名称", "差异项目", "责任部门", "差异金额", "差异率%", "状态", "原因", "填写人"}}
	labels := make(map[uint][2]string, len(view.Products))
	for _, p := range view.Products {
		labels[p.ID] = [2]string{p.Code, p.Name}
		line(p.Code, p.Name, p.Output, p.Standard, p.Actual, p.Amount, p.Items)
		for _, item := range p.Items {
			if !item.NeedsReason && item.Reason == "" {
				continue
			}
			var percent any = "标准为 0"
			if item.Percent != nil {
				percent = *item.Percent
			}
			state := "已写原因"
			switch {
			case item.Pending && item.Reason != "":
				state = "金额已变，待确认"
			case item.Pending:
				state = "待写原因"
			case !item.NeedsReason:
				state = "未超过界限"
			}
			reasons = append(reasons, []any{p.Code, p.Name, itemLabels[item.Item][0], itemLabels[item.Item][1], item.Amount, percent, state, item.Reason, item.Author})
		}
	}
	line("合计", "", "", view.Standard, view.Actual, view.Amount, view.Items)

	details := [][]any{{"产品编码", "产品名称", "物料编码", "物料名称", "单位", "标准用量", "标准单价", "标准金额", "实际用量", "实际金额", "用量差", "价格差"}}
	var materials []model.Material
	if err := s.db.Where("month = ?", month).Order("id").Find(&materials).Error; err != nil {
		return nil, "", err
	}
	outputs := make(map[uint]float64, len(view.Products))
	for _, p := range view.Products {
		outputs[p.ID] = p.Output
	}
	for _, m := range materials {
		label, found := labels[m.ProductID]
		if !found {
			return nil, "", invalid("数据正在重新上传，请稍后再导出")
		}
		details = append(details, []any{label[0], label[1], m.Code, m.Name, m.Unit, round6(m.UnitUsage * outputs[m.ProductID]), m.StdPrice, yuan(m.Std), m.ActualQty, yuan(m.Actual), yuan(m.Usage), yuan(m.Price)})
	}
	data, err := workbook([]table{{"汇总", summary}, {"差异原因", reasons}, {"材料明细", details}})
	name := "标准成本对比-" + month
	if view.ClosedAt == nil {
		name += "-未完成"
	}
	return data, name + ".xlsx", err
}
