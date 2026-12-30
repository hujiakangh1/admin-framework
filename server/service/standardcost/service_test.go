package standardcost

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const month = "2026-11"

func setup(t *testing.T) *Service {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.AutoMigrate(&model.Setting{}, &model.Month{}, &model.Product{}, &model.Material{}, &model.Note{}))
	s := NewService(db)
	s.now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, beijing) }
	return s
}

// P1 is the example of the design, for 1000 pieces: standard 2.0 kg at 10,
// actual 2.25 kg at 11. Hours: standard 0.5 at 40 and 20, actual 520 hours.
func products() [][]any {
	return [][]any{
		{"P1", "产品一", 1000, 0.5, 40, 20, 520, 22000, 10500},
		{"P2", "产品二", 10, 0, 0, 0, 0, 0, 0},
	}
}

func materials() [][]any {
	return [][]any{
		{"P1", "M1", "钢板", "kg", 2, 10, 2250, 24750},
		{"P2", "M1", "钢板", "kg", 1, 10, 10, 100},
	}
}

func workbookOf(t *testing.T, s *Service, products, materials [][]any) []byte {
	data, name, err := s.Template(month)
	require.NoError(t, err)
	require.Equal(t, "标准成本对比模板-2026-11.xlsx", name)
	file, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer file.Close()
	for name, rows := range map[string][][]any{sheetProducts: products, sheetMaterials: materials} {
		for i := range rows {
			cell, _ := excelize.CoordinatesToCellName(1, i+2)
			require.NoError(t, file.SetSheetRow(name, cell, &rows[i]))
		}
	}
	var buffer bytes.Buffer
	require.NoError(t, file.Write(&buffer))
	return buffer.Bytes()
}

func (s *Service) load(t *testing.T, products, materials [][]any) error {
	return s.Import(month, "十一月.xlsx", bytes.NewReader(workbookOf(t, s, products, materials)), 1)
}

func amounts(items []Item) (list []float64) {
	for _, item := range items {
		list = append(list, item.Amount)
	}
	return list
}

func (s *Service) view(t *testing.T) MonthView {
	view, err := s.Month(month)
	require.NoError(t, err)
	return view
}

func TestDifferencesFollowTheDesignAndAddUp(t *testing.T) {
	s := setup(t)
	require.Nil(t, s.view(t).ImportedAt)
	require.NoError(t, s.load(t, products(), materials()))
	view := s.view(t)
	p := view.Products[0]
	// 2.5 and 2.25 per piece; (520-500)*40, 22000-40*520, 10500-20*500.
	require.Equal(t, []float64{2500, 2250, 800, 1200, 500}, amounts(p.Items))
	require.Equal(t, 50000.0, p.Standard)
	require.Equal(t, 57250.0, p.Actual)
	require.Equal(t, 7250.0, p.Amount)
	require.Equal(t, 12.5, *p.Items[0].Percent)
	require.Nil(t, view.Products[1].Items[2].Percent)
	// Labor usage is 4% and below 1000, overhead 5% is not above the limit.
	for i, large := range []bool{true, true, false, true, false} {
		require.Equal(t, large, p.Items[i].NeedsReason, i)
	}
	require.Equal(t, 3, view.Pending)
	require.Equal(t, 7250.0, view.Amount)

	detail, err := s.Product(p.ID)
	require.NoError(t, err)
	require.Equal(t, 500.0, detail.StdHours)
	require.Equal(t, MaterialView{Code: "M1", Name: "钢板", Unit: "kg", StdQty: 2000, StdPrice: 10, ActualQty: 2250, Standard: 20000, Actual: 24750, Usage: 2500, Price: 2250}, detail.Materials[0])
}

func TestPartsAddUpToTheCent(t *testing.T) {
	s := setup(t)
	require.NoError(t, s.load(t, [][]any{{"P1", "一", 7, 0.333333, 33.337, 11.119, 2.5, 80.01, 25.55}}, [][]any{
		{"P1", "M1", "甲", "", 0.333333, 1.234567, 2.4, 3.01},
		{"P1", "M2", "乙", "", 1.111111, 0.987654, -0.5, -0.49},
		{"P1", "M3", "丙", "", 0, 3.3333, 1, 0},
	}))
	p := s.view(t).Products[0]
	var sum int64
	for _, item := range p.Items {
		sum += item.cents
	}
	require.Equal(t, toCents(p.Amount), sum)
}

func TestImportRefusesTheWholeFile(t *testing.T) {
	s := setup(t)
	require.NoError(t, s.load(t, products(), materials()))

	err := s.load(t, [][]any{
		{"P1", "产品一", 0, "", "x", 20, 520, 1, 1},
		{"P1", "产品一", 1, -1, 1, 1, 1, 1, 1},
		{"P3", "产品三", 1, 1, 1, 1, 1, 1, 1},
	}, [][]any{
		{"P1", "M1", "钢板", "kg", 2, 10, 1, 1},
		{},
		{"P1", "M1", "钢板", "kg", 2, 10, 1, 1},
		{"P9", "M1", "钢板", "kg", 2, 10, 1, 1},
	})
	var refused Invalid
	require.ErrorAs(t, err, &refused)
	for _, want := range []string{
		"“产品”第 2 行：单位标准工时没有填，没有时请填 0", "“产品”第 2 行：标准人工费率不是数字", "“产品”第 2 行：完工数量要是大于 0 的数",
		"“产品”第 3 行：单位标准工时不能是负数", "“产品”第 3 行：产品 P1 与第 2 行重复", "“产品”第 4 行：产品 P3 在“材料”表里没有数据",
		"“材料”第 4 行：产品 P1 的物料 M1 与第 2 行重复", "“材料”第 5 行：产品 P9 不在“产品”表里",
	} {
		require.Contains(t, err.Error(), want)
	}
	require.Len(t, s.view(t).Products, 2) // the earlier upload is still there

	require.ErrorContains(t, s.load(t, nil, nil), "没有数据")
	require.ErrorContains(t, s.load(t, [][]any{{"P1", "一", 1e10, 1, 1, 1, 1, 1, 1}}, [][]any{{"P1", "M1", "甲", "", 1e10, 1e10, 1, 1}}), "金额太大")
	data := workbookOf(t, s, products(), materials())
	require.ErrorContains(t, s.Import("2026-10", "a.xlsx", bytes.NewReader(data), 1), "与选择的 2026-10 不同")
	require.ErrorContains(t, s.Import("2026-12", "a.xlsx", bytes.NewReader(data), 1), "还没有结束")
	require.ErrorContains(t, s.Import(month, "a.xlsx", bytes.NewReader([]byte("no")), 1), "打不开")
	require.ErrorContains(t, s.Import(month, "a.xlsx", bytes.NewReader(make([]byte, MaxFileSize+1)), 1), "10 MB")
}

func TestColumnsMayMoveAndTextsKeepZeros(t *testing.T) {
	s := setup(t)
	file, err := excelize.OpenReader(bytes.NewReader(workbookOf(t, s, nil, nil)))
	require.NoError(t, err)
	defer file.Close()
	require.NoError(t, file.SetSheetRow(sheetProducts, "A1", &[]any{"备注", "产品名称", "产品编码", "完工数量", "单位标准工时", "标准人工费率", "标准制造费率", "实际工时", "实际人工金额", "实际制造费用"}))
	require.NoError(t, file.SetSheetRow(sheetProducts, "A2", &[]any{"x", "一", "0012", "1,000", 0, 0, 0, 0, 0, 0}))
	require.NoError(t, file.SetSheetRow(sheetMaterials, "A2", &[]any{"0012", "007", "甲", "", 1, 1, 1000, 1234.5}))
	style, err := file.NewStyle(&excelize.Style{NumFmt: 3}) // shown as 1,235
	require.NoError(t, err)
	require.NoError(t, file.SetCellStyle(sheetMaterials, "H2", "H2", style))
	var buffer bytes.Buffer
	require.NoError(t, file.Write(&buffer))
	require.NoError(t, s.Import(month, "a.xlsx", &buffer, 1))
	p := s.view(t).Products[0]
	require.Equal(t, "0012", p.Code)
	require.Equal(t, 1234.5, p.Actual)
}

// Finance uses the file of the last month again and types the new month, which
// Excel turns into a date.
func TestMonthMayBeADate(t *testing.T) {
	s := setup(t)
	upload := func(value any) error {
		file, err := excelize.OpenReader(bytes.NewReader(workbookOf(t, s, products(), materials())))
		require.NoError(t, err)
		defer file.Close()
		require.NoError(t, file.SetCellValue(sheetNotes, "B1", value))
		var buffer bytes.Buffer
		require.NoError(t, file.Write(&buffer))
		return s.Import(month, "a.xlsx", &buffer, 1)
	}
	require.NoError(t, upload(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)))
	require.ErrorContains(t, upload(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)), "月份是“2026-10”")
	require.ErrorContains(t, upload("十一月"), "月份是“十一月”")
	require.ErrorContains(t, upload(202611), "月份是“202611”")
}

func TestTemplateKeepsCodesAsText(t *testing.T) {
	data, _, err := setup(t).Template(month)
	require.NoError(t, err)
	file, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer file.Close()
	for _, cell := range [][2]string{{sheetNotes, "B1"}, {sheetProducts, "A500"}, {sheetMaterials, "A500"}, {sheetMaterials, "B500"}} {
		id, err := file.GetCellStyle(cell[0], cell[1])
		require.NoError(t, err)
		style, err := file.GetStyle(id)
		require.NoError(t, err)
		require.Equal(t, textFormat, style.NumFmt, cell)
	}
}

// Excel refuses such a file, but Go reads it.
func TestFilesHaveNoRepeatedAttributes(t *testing.T) {
	s := setup(t)
	template, _, err := s.Template(month)
	require.NoError(t, err)
	require.NoError(t, s.load(t, products(), materials()))
	export, _, err := s.Export(month)
	require.NoError(t, err)
	for _, data := range [][]byte{template, export} {
		archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		require.NoError(t, err)
		for _, part := range archive.File {
			content, err := part.Open()
			require.NoError(t, err)
			decoder := xml.NewDecoder(content)
			for {
				token, err := decoder.RawToken()
				if err == io.EOF {
					break
				}
				require.NoError(t, err)
				if start, ok := token.(xml.StartElement); ok {
					seen := map[xml.Name]bool{}
					for _, attr := range start.Attr {
						require.False(t, seen[attr.Name], "%s: %v", part.Name, attr.Name)
						seen[attr.Name] = true
					}
				}
			}
			_ = content.Close()
		}
	}
}

func TestReasonsAndClosing(t *testing.T) {
	s := setup(t)
	require.NoError(t, s.load(t, products(), materials()))
	note := func(item string, amount float64) error {
		return s.SaveNote(NoteInput{Month: month, ProductCode: "P1", Item: item, Amount: amount, Reason: " 试产损耗 "}, 7, "张三")
	}
	require.ErrorContains(t, note(model.ItemMaterialUsage, 1), "差异已经变化")
	require.ErrorContains(t, note("x", 0), "差异已经变化")
	require.NoError(t, note(model.ItemMaterialUsage, 2500))
	require.NoError(t, note(model.ItemMaterialPrice, 2250))
	require.ErrorContains(t, s.Close(month, 1), "还有 1 条")
	require.NoError(t, note(model.ItemLaborRate, 1200))
	view := s.view(t)
	require.Zero(t, view.Pending)
	require.Equal(t, "试产损耗", view.Products[0].Items[0].Reason)
	require.Equal(t, "张三", view.Products[0].Items[0].Author)

	// Only the difference that changed has to be explained again.
	changed := materials()
	changed[0][7] = 25000
	require.NoError(t, s.load(t, products(), changed))
	items := s.view(t).Products[0].Items
	require.False(t, items[0].Pending)
	require.True(t, items[1].Pending)
	require.Equal(t, "试产损耗", items[1].Reason)
	require.NoError(t, note(model.ItemMaterialPrice, 2500))
	var notes int64
	require.NoError(t, s.db.Model(&model.Note{}).Count(&notes).Error)
	require.EqualValues(t, 3, notes)

	require.NoError(t, s.Close(month, 1))
	require.NotNil(t, s.view(t).ClosedAt)
	require.ErrorContains(t, s.Close(month, 1), "已完成")
	require.ErrorContains(t, s.load(t, products(), materials()), "已完成")
	require.ErrorContains(t, note(model.ItemMaterialPrice, 2500), "已完成")
	require.NoError(t, s.SaveLimits(Limits{Percent: 0, MinAmount: 0}, 1))
	require.Equal(t, 5.0, s.view(t).Percent) // a closed month stays as it is

	require.ErrorContains(t, s.Reopen(month, " "), "请填写")
	require.NoError(t, s.Reopen(month, "补录"))
	require.ErrorContains(t, s.Reopen(month, "补录"), "没有完成")
	require.NoError(t, note(model.ItemMaterialPrice, 2500))
}

func TestLimitsApplyToOpenMonths(t *testing.T) {
	s := setup(t)
	limits, err := s.Limits()
	require.NoError(t, err)
	require.Equal(t, Limits{Percent: 5, MinAmount: 1000}, limits)
	require.NoError(t, s.load(t, products(), materials()))
	require.NoError(t, s.SaveLimits(Limits{Percent: 0, MinAmount: 0}, 1))
	view := s.view(t)
	require.Equal(t, 5, view.Pending)
	require.Zero(t, view.Percent)
	other, err := s.Month("2026-10")
	require.NoError(t, err)
	require.Equal(t, []string{month}, other.Others)
	require.Error(t, s.SaveLimits(Limits{Percent: -1}, 1))
	require.Error(t, s.SaveLimits(Limits{MinAmount: 1e10}, 1))
}

func TestExport(t *testing.T) {
	s := setup(t)
	_, _, err := s.Export(month)
	require.ErrorContains(t, err, "还没有上传")
	rows := products()
	rows[0][1] = "=1+1"
	require.NoError(t, s.load(t, rows, materials()))
	data, name, err := s.Export(month)
	require.NoError(t, err)
	require.Equal(t, "标准成本对比-2026-11-未完成.xlsx", name)
	file, err := excelize.OpenReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer file.Close()
	formula, err := file.GetCellFormula("汇总", "B2")
	require.NoError(t, err)
	require.Empty(t, formula)
	summary, err := file.GetRows("汇总")
	require.NoError(t, err)
	require.Equal(t, []string{"P1", "=1+1", "1000", "50000", "57250", "7250", "2500", "2250", "800", "1200", "500"}, summary[1])
	require.Equal(t, "合计", summary[3][0])
	reasons, err := file.GetRows("差异原因")
	require.NoError(t, err)
	require.Len(t, reasons, 4)
	require.Equal(t, []string{"P1", "=1+1", "材料用量", "生产", "2500", "12.5", "待写原因"}, reasons[1])
	details, err := file.GetRows("材料明细")
	require.NoError(t, err)
	require.Len(t, details, 3)
}

// The largest file must not take long or fail in the database.
func TestLargeFile(t *testing.T) {
	s := setup(t)
	var many, parts [][]any
	for i := range 2000 {
		code := "P" + time.Duration(i).String()
		many = append(many, []any{code, "产品", 10, 1, 40, 20, 11, 450, 210})
		for j := range 5 {
			parts = append(parts, []any{code, "M" + time.Duration(j).String(), "料", "kg", 1, 10, 11, 120})
		}
	}
	require.NoError(t, s.load(t, many, parts))
	require.Len(t, s.view(t).Products, 2000)
}
