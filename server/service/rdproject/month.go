package rdproject

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type MonthView struct {
	Month    string     `json:"month"`
	LockedAt *time.Time `json:"lockedAt"`
	// Open hours that would be lost by locking the month now.
	Draft     float64 `json:"draft"`
	Submitted float64 `json:"submitted"`
	Confirmed float64 `json:"confirmed"`
	// Missing are the enabled people without submitted or confirmed hours.
	Missing []string `json:"missing"`
}

func (s *Service) Month(month string) (MonthView, error) {
	view := MonthView{Month: month, Missing: []string{}}
	if err := checkMonth(month); err != nil {
		return view, err
	}
	var lock model.MonthLock
	switch err := s.db.First(&lock, "month = ?", month).Error; {
	case err == nil:
		view.LockedAt = &lock.CreatedAt
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return view, err
	}
	rows, err := s.progress(s.db, month+"-01", month+"-31")
	for _, row := range rows {
		view.Draft += row.Draft
		view.Submitted += row.Submitted
		view.Confirmed += row.Confirmed
		if row.Submitted+row.Confirmed == 0 {
			view.Missing = append(view.Missing, row.EmployeeNo+" "+row.Name)
		}
	}
	return view, err
}

// LockMonth cannot be undone; later corrections are adjustments.
func (s *Service) LockMonth(month string, operator uint) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	if month >= s.today()[:7] {
		return invalid("%s 还没有结束，不能锁定", month)
	}
	return s.write(func(tx *gorm.DB) error {
		locked, err := lockedMonths(tx)
		if err != nil {
			return err
		}
		if locked[month] {
			return invalid("%s 已经锁定", month)
		}
		var waiting int64
		if err := tx.Model(&model.TimesheetLine{}).Where("work_date BETWEEN ? AND ? AND status = ?", month+"-01", month+"-31", model.LineSubmitted).Count(&waiting).Error; err != nil {
			return err
		}
		if waiting > 0 {
			return invalid("%s 还有 %d 条工时待确认，请先确认或退回", month, waiting)
		}
		return tx.Create(&model.MonthLock{Month: month, LockedBy: operator}).Error
	})
}

type AdjustmentInput struct {
	Month      string  `json:"month"`
	WorkDate   string  `json:"workDate"`
	EmployeeNo string  `json:"employeeNo"`
	Target     string  `json:"target"`
	Hours      float64 `json:"hours"` // negative to take hours away
	Reason     string  `json:"reason"`
}

type AdjustmentView struct {
	ID         uint      `json:"id"`
	Month      string    `json:"month"`
	WorkDate   string    `json:"workDate"`
	EmployeeNo string    `json:"employeeNo"`
	Name       string    `json:"name"`
	Label      string    `json:"label"`
	Hours      float64   `json:"hours"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (s *Service) Adjustments(month string) ([]AdjustmentView, error) {
	views := []AdjustmentView{}
	if err := checkMonth(month); err != nil {
		return views, err
	}
	b, err := loadBook(s.db, "")
	if err != nil {
		return views, err
	}
	people, err := s.people(s.db)
	if err != nil {
		return views, err
	}
	var rows []model.Adjustment
	err = s.db.Where("month = ?", month).Order("id DESC").Find(&rows).Error
	for _, row := range rows {
		views = append(views, AdjustmentView{
			ID: row.ID, Month: row.Month, WorkDate: row.WorkDate, EmployeeNo: row.EmployeeNo, Name: people[row.EmployeeNo].Name,
			Label: b.label(target{category: row.Category, benefit: row.Benefit, projectID: row.ProjectID}),
			Hours: hoursOf(row.HalfHours), Reason: row.Reason, CreatedAt: row.CreatedAt,
		})
	}
	return views, err
}

func (s *Service) Adjust(in AdjustmentInput, operator uint) error {
	if err := checkMonth(in.Month); err != nil {
		return err
	}
	if err := checkDate(in.WorkDate, "原日期"); err != nil {
		return err
	}
	if err := text(&in.Reason, "调整原因", 200, true); err != nil {
		return err
	}
	t, err := parseTarget(in.Target)
	if err != nil {
		return err
	}
	half, err := halves(in.Hours)
	if err != nil {
		return err
	}
	if half == 0 {
		return invalid("增减的工时不能是 0")
	}
	if in.Month > s.today()[:7] {
		return invalid("不能记入以后的月份")
	}
	return s.write(func(tx *gorm.DB) error {
		b, err := loadBook(tx, in.EmployeeNo)
		if err != nil {
			return err
		}
		if !b.locked[in.WorkDate[:7]] {
			return invalid("%s 还没有锁定，请直接退回工时修改", in.WorkDate[:7])
		}
		if b.locked[in.Month] {
			return invalid("%s 已锁定，请记入之后的月份", in.Month)
		}
		if in.Month < in.WorkDate[:7] {
			return invalid("记入的月份不能早于原日期")
		}
		people, err := s.people(tx)
		if err != nil {
			return err
		}
		person, ok := people[in.EmployeeNo]
		if !ok {
			return invalid("工号 %s 不在“研发人员”里", in.EmployeeNo)
		}
		if half > 0 {
			if err := b.check(t, in.WorkDate); err != nil {
				return err
			}
		}
		// What the day adds up to so far, with earlier adjustments.
		var lines []model.TimesheetLine
		if err := tx.Where("employee_no = ? AND work_date = ? AND status = ?", in.EmployeeNo, in.WorkDate, model.LineConfirmed).Find(&lines).Error; err != nil {
			return err
		}
		var earlier []model.Adjustment
		if err := tx.Where("employee_no = ? AND work_date = ?", in.EmployeeNo, in.WorkDate).Find(&earlier).Error; err != nil {
			return err
		}
		day, same, department := half, half, person.Department
		for _, line := range lines {
			day += line.HalfHours
			department = line.Department
			if line.Target == t.key {
				same += line.HalfHours
			}
		}
		for _, row := range earlier {
			day += row.HalfHours
			if row.Target == t.key {
				same += row.HalfHours
			}
		}
		if same < 0 {
			return invalid("减少的工时超过了这一天已确认的 %s", hoursText(same-half))
		}
		if day > dayLimit {
			return invalid("%s 合计超过 24 小时", in.WorkDate)
		}
		return tx.Create(&model.Adjustment{Month: in.Month, WorkDate: in.WorkDate, EmployeeNo: in.EmployeeNo, Target: t.key, Category: t.category, ProjectID: t.projectID, Benefit: t.benefit, HalfHours: half, Department: department, Reason: in.Reason, OperatorID: operator}).Error
	})
}

// exportRow is one line of the detail sheet.
type exportRow struct {
	employeeNo, name, department, date, category, code, project, benefit, stage, treatment, source, note string
	half                                                                                                 int
}

var categoryLabels = map[string]string{model.CategoryProject: "项目", model.CategoryCommon: "研发公共", model.CategoryNonRD: "非研发"}

func (s *Service) exportRows(month string) ([]exportRow, error) {
	b, err := loadBook(s.db, "")
	if err != nil {
		return nil, err
	}
	people, err := s.people(s.db)
	if err != nil {
		return nil, err
	}
	var lines []model.TimesheetLine
	if err := s.db.Where("work_date BETWEEN ? AND ? AND status = ?", month+"-01", month+"-31", model.LineConfirmed).Find(&lines).Error; err != nil {
		return nil, err
	}
	var adjustments []model.Adjustment
	if err := s.db.Where("month = ?", month).Order("id").Find(&adjustments).Error; err != nil {
		return nil, err
	}
	rows := []exportRow{}
	add := func(employeeNo, department, date string, t target, half int, source, note string) {
		row := exportRow{employeeNo: employeeNo, name: people[employeeNo].Name, department: department, date: date, category: categoryLabels[t.category], benefit: t.benefit, half: half, source: source, note: note}
		switch t.category {
		case model.CategoryProject:
			project := b.projects[t.projectID]
			row.code, row.project = project.Code, project.Name
			row.stage = labels[b.phases.at(project.ID, model.PhaseStage, date)]
			row.treatment = labels[b.phases.at(project.ID, model.PhaseTreatment, date)]
		case model.CategoryCommon:
			row.treatment = labels[model.TreatmentExpense]
		}
		rows = append(rows, row)
	}
	for _, line := range lines {
		add(line.EmployeeNo, line.Department, line.WorkDate, lineTarget(line), line.HalfHours, "工时", line.Note)
	}
	for _, row := range adjustments {
		add(row.EmployeeNo, row.Department, row.WorkDate, target{category: row.Category, benefit: row.Benefit, projectID: row.ProjectID}, row.HalfHours, "调整", row.Reason)
	}
	slices.SortStableFunc(rows, func(x, y exportRow) int {
		return strings.Compare(x.employeeNo+"|"+x.date+"|"+x.code, y.employeeNo+"|"+y.date+"|"+y.code)
	})
	return rows, nil
}

// Export writes the confirmed hours and the adjustments of a month.
func (s *Service) Export(month string) ([]byte, string, error) {
	view, err := s.Month(month)
	if err != nil {
		return nil, "", err
	}
	rows, err := s.exportRows(month)
	if err != nil {
		return nil, "", err
	}
	detail := [][]any{{"工号", "姓名", "部门", "日期", "去向", "项目编号", "项目名称", "受益部门", "阶段", "核算方式", "工时", "来源", "备注或原因"}}
	type group struct{ department, category, code, project, benefit, treatment string }
	totals, order := map[group]int{}, []group{}
	for _, r := range rows {
		detail = append(detail, []any{r.employeeNo, r.name, r.department, r.date, r.category, r.code, r.project, r.benefit, r.stage, r.treatment, hoursOf(r.half), r.source, r.note})
		g := group{r.department, r.category, r.code, r.project, r.benefit, r.treatment}
		if _, ok := totals[g]; !ok {
			order = append(order, g)
		}
		totals[g] += r.half
	}
	slices.SortFunc(order, func(x, y group) int {
		return strings.Compare(x.department+"|"+x.category+"|"+x.code+"|"+x.benefit+"|"+x.treatment, y.department+"|"+y.category+"|"+y.code+"|"+y.benefit+"|"+y.treatment)
	})
	summary := [][]any{{"部门", "去向", "项目编号", "项目名称", "受益部门", "核算方式", "工时"}}
	sum := 0
	for _, g := range order {
		summary = append(summary, []any{g.department, g.category, g.code, g.project, g.benefit, g.treatment, hoursOf(totals[g])})
		sum += totals[g]
	}
	summary = append(summary, []any{"合计", "", "", "", "", "", hoursOf(sum)})

	file := excelize.NewFile()
	defer file.Close()
	if err := file.SetSheetName("Sheet1", "汇总"); err != nil {
		return nil, "", err
	}
	if _, err := file.NewSheet("明细"); err != nil {
		return nil, "", err
	}
	// Texts are written as texts, so none of them can become a formula.
	for sheet, table := range map[string][][]any{"汇总": summary, "明细": detail} {
		for i := range table {
			cell, err := excelize.CoordinatesToCellName(1, i+1)
			if err != nil {
				return nil, "", err
			}
			if err := file.SetSheetRow(sheet, cell, &table[i]); err != nil {
				return nil, "", err
			}
		}
		if err := file.SetColWidth(sheet, "A", "M", 14); err != nil {
			return nil, "", err
		}
	}
	var buffer bytes.Buffer
	if err := file.Write(&buffer); err != nil {
		return nil, "", err
	}
	name := "研发工时-" + month
	if view.LockedAt == nil {
		name += "-未锁定"
	}
	return buffer.Bytes(), name + ".xlsx", nil
}
