package rdproject

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"gorm.io/gorm"
)

const dayLimit = 48 // half hours, until attendance is available

// target says where hours go. key identifies it within a day.
type target struct {
	key, category, benefit string
	projectID              uint
}

// parseTarget reads "common", "p:<project id>" or "n:<benefit department>".
func parseTarget(key string) (target, error) {
	if key == model.CategoryCommon {
		return target{key: key, category: model.CategoryCommon}, nil
	}
	if id, ok := strings.CutPrefix(key, "p:"); ok {
		if n, err := strconv.ParseUint(id, 10, 32); err == nil && n > 0 && projectKey(uint(n)) == key {
			return target{key: key, category: model.CategoryProject, projectID: uint(n)}, nil
		}
	}
	if name, ok := strings.CutPrefix(key, "n:"); ok && name != "" {
		return target{key: key, category: model.CategoryNonRD, benefit: name}, nil
	}
	return target{}, invalid("工时去向不正确，请刷新页面")
}

func projectKey(id uint) string { return "p:" + strconv.FormatUint(uint64(id), 10) }

// book holds what is needed to name and check targets.
type book struct {
	projects map[uint]model.Project
	phases   timeline
	members  map[uint]model.ProjectMember // of one person
	benefits []string
	locked   map[string]bool
}

func loadBook(tx *gorm.DB, employeeNo string) (book, error) {
	b := book{projects: map[uint]model.Project{}, members: map[uint]model.ProjectMember{}}
	var projects []model.Project
	if err := tx.Order("code").Find(&projects).Error; err != nil {
		return b, err
	}
	for _, project := range projects {
		b.projects[project.ID] = project
	}
	var members []model.ProjectMember
	if err := tx.Where("employee_no = ?", employeeNo).Find(&members).Error; err != nil {
		return b, err
	}
	for _, member := range members {
		b.members[member.ProjectID] = member
	}
	var err error
	if b.phases, err = loadTimeline(tx); err != nil {
		return b, err
	}
	if b.benefits, err = benefits(tx); err != nil {
		return b, err
	}
	b.locked, err = lockedMonths(tx)
	return b, err
}

func (b book) label(t target) string {
	switch t.category {
	case model.CategoryCommon:
		return "研发公共"
	case model.CategoryNonRD:
		return "非研发：" + t.benefit
	}
	project := b.projects[t.projectID]
	return project.Code + " " + project.Name
}

// open reports whether the person may book the project on that day.
func (b book) open(projectID uint, date string) bool {
	return b.phases.at(projectID, model.PhaseStatus, date) == model.StatusActive && isMember(b.members[projectID], date)
}

func (b book) check(t target, date string) error {
	switch t.category {
	case model.CategoryNonRD:
		if !slices.Contains(b.benefits, t.benefit) {
			return invalid("受益部门“%s”不可用，请重新选择", t.benefit)
		}
	case model.CategoryProject:
		if _, ok := b.projects[t.projectID]; !ok {
			return invalid("项目不存在，请刷新页面")
		}
		if !isMember(b.members[t.projectID], date) {
			return invalid("%s 本人不是“%s”的成员", date, b.label(t))
		}
		if !b.open(t.projectID, date) {
			return invalid("%s “%s”不是进行中，不能填工时", date, b.label(t))
		}
	}
	return nil
}

func lineTarget(line model.TimesheetLine) target {
	return target{key: line.Target, category: line.Category, benefit: line.Benefit, projectID: line.ProjectID}
}

// weekDays returns Monday to Sunday.
func weekDays(monday string) ([]string, error) {
	if err := checkDate(monday, "周一日期"); err != nil {
		return nil, err
	}
	start, _ := time.Parse(dateLayout, monday)
	if start.Weekday() != time.Monday {
		return nil, invalid("%s 不是周一", monday)
	}
	days := make([]string, 7)
	for i := range days {
		days[i] = start.AddDate(0, 0, i).Format(dateLayout)
	}
	return days, nil
}

func mondayOf(date string) string {
	day, _ := time.Parse(dateLayout, date)
	return day.AddDate(0, 0, -(int(day.Weekday())+6)%7).Format(dateLayout)
}

type LineView struct {
	Date   string  `json:"date"`
	Target string  `json:"target"`
	Label  string  `json:"label"`
	Hours  float64 `json:"hours"`
	Note   string  `json:"note"`
	Status string  `json:"status"`
	Reason string  `json:"reason"`
}

type DayView struct {
	Date   string `json:"date"`
	Locked bool   `json:"locked"`
	Future bool   `json:"future"`
}

type TargetView struct {
	Target string `json:"target"`
	Label  string `json:"label"`
	// Dates are the days of the week on which it may be chosen.
	Dates []string `json:"dates"`
}

type WeekView struct {
	Name    string       `json:"name"`
	Monday  string       `json:"monday"`
	Days    []DayView    `json:"days"`
	Lines   []LineView   `json:"lines"`
	Targets []TargetView `json:"targets"`
	// Manages is true for the manager of any project.
	Manages bool `json:"manages"`
}

// Week returns the week of one person; an empty monday means this week.
func (s *Service) Week(person model.Person, monday string) (WeekView, error) {
	today := s.today()
	if monday == "" {
		monday = mondayOf(today)
	}
	view := WeekView{Name: person.Name, Monday: monday, Lines: []LineView{}, Targets: []TargetView{}}
	days, err := weekDays(monday)
	if err != nil {
		return view, err
	}
	b, err := loadBook(s.db, person.EmployeeNo)
	if err != nil {
		return view, err
	}
	for _, day := range days {
		view.Days = append(view.Days, DayView{Date: day, Locked: b.locked[day[:7]], Future: day > today})
	}
	ids := []uint{}
	for id, project := range b.projects {
		ids = append(ids, id)
		view.Manages = view.Manages || project.ManagerNo == person.EmployeeNo
	}
	slices.SortFunc(ids, func(x, y uint) int { return strings.Compare(b.projects[x].Code, b.projects[y].Code) })
	for _, id := range ids {
		open := []string{}
		for _, day := range days {
			if b.open(id, day) {
				open = append(open, day)
			}
		}
		if len(open) > 0 {
			t := target{key: projectKey(id), category: model.CategoryProject, projectID: id}
			view.Targets = append(view.Targets, TargetView{Target: t.key, Label: b.label(t), Dates: open})
		}
	}
	others := []target{{key: model.CategoryCommon, category: model.CategoryCommon}}
	for _, name := range b.benefits {
		others = append(others, target{key: "n:" + name, category: model.CategoryNonRD, benefit: name})
	}
	for _, t := range others {
		view.Targets = append(view.Targets, TargetView{Target: t.key, Label: b.label(t), Dates: days})
	}
	lines, err := weekLines(s.db, person.EmployeeNo, days)
	for _, line := range lines {
		view.Lines = append(view.Lines, LineView{Date: line.WorkDate, Target: line.Target, Label: b.label(lineTarget(line)), Hours: hoursOf(line.HalfHours), Note: line.Note, Status: line.Status, Reason: line.ReturnReason})
	}
	return view, err
}

func weekLines(tx *gorm.DB, employeeNo string, days []string) ([]model.TimesheetLine, error) {
	var lines []model.TimesheetLine
	return lines, tx.Where("employee_no = ? AND work_date BETWEEN ? AND ?", employeeNo, days[0], days[6]).Order("work_date, id").Find(&lines).Error
}

type LineInput struct {
	Date   string  `json:"date"`
	Target string  `json:"target"`
	Hours  float64 `json:"hours"`
	Note   string  `json:"note"`
}

type WeekInput struct {
	Monday string      `json:"monday"`
	Lines  []LineInput `json:"lines"`
	Submit bool        `json:"submit"`
}

// SaveWeek replaces the drafts and returned lines of a week. Lines that are
// submitted or confirmed stay, whether or not the input repeats them.
func (s *Service) SaveWeek(person model.Person, in WeekInput) error {
	days, err := weekDays(in.Monday)
	if err != nil {
		return err
	}
	if len(in.Lines) > 500 {
		return invalid("一周最多 500 条工时")
	}
	return s.write(func(tx *gorm.DB) error {
		b, err := loadBook(tx, person.EmployeeNo)
		if err != nil {
			return err
		}
		old, err := weekLines(tx, person.EmployeeNo, days)
		if err != nil {
			return err
		}
		key := func(date, target string) string { return date + "|" + target }
		fixed, editable := map[string]model.TimesheetLine{}, map[string]model.TimesheetLine{}
		total := map[string]int{}
		for _, line := range old {
			if slices.Contains(counted, line.Status) || b.locked[line.WorkDate[:7]] {
				fixed[key(line.WorkDate, line.Target)] = line
				total[line.WorkDate] += line.HalfHours
			} else {
				editable[key(line.WorkDate, line.Target)] = line
			}
		}
		next, seen, today := []model.TimesheetLine{}, map[string]bool{}, s.today()
		for _, input := range in.Lines {
			half, err := halves(input.Hours)
			if err != nil {
				return err
			}
			if half < 0 {
				return invalid("工时不能是负数")
			}
			if err := text(&input.Note, "备注", 200, false); err != nil {
				return err
			}
			k := key(input.Date, input.Target)
			if seen[k] {
				return invalid("%s 有重复的去向", input.Date)
			}
			seen[k] = true
			if line, ok := fixed[k]; ok {
				if line.HalfHours != half || line.Note != input.Note {
					return invalid("%s 的工时已提交或已锁定，不能修改，请刷新页面", input.Date)
				}
				continue
			}
			if half == 0 {
				continue
			}
			if !slices.Contains(days, input.Date) {
				return invalid("日期 %s 不在这一周", input.Date)
			}
			if input.Date > today {
				return invalid("%s 还没到，不能提前填", input.Date)
			}
			if b.locked[input.Date[:7]] {
				return invalid("%s 已锁定，不能再填", input.Date[:7])
			}
			t, err := parseTarget(input.Target)
			if err != nil {
				return err
			}
			if err := b.check(t, input.Date); err != nil {
				return err
			}
			line, ok := editable[k]
			if !ok {
				line = model.TimesheetLine{EmployeeNo: person.EmployeeNo, WorkDate: input.Date, Target: t.key, Category: t.category, ProjectID: t.projectID, Benefit: t.benefit, Status: model.LineDraft}
			}
			line.HalfHours, line.Note = half, input.Note
			total[input.Date] += half
			if total[input.Date] > dayLimit {
				return invalid("%s 合计超过 24 小时", input.Date)
			}
			next = append(next, line)
			delete(editable, k)
		}
		for _, line := range editable {
			if err := tx.Delete(&line).Error; err != nil {
				return err
			}
		}
		if in.Submit {
			if len(next) == 0 {
				return invalid("没有要提交的工时")
			}
			now := s.now()
			for i := range next {
				next[i].Status, next[i].SubmittedAt, next[i].Department = model.LineSubmitted, &now, person.Department
				next[i].ReturnReason, next[i].DecidedAt, next[i].DecidedBy = "", nil, ""
			}
			if err := record(tx, person.EmployeeNo, days[0], "submit", "", next, "", person.EmployeeNo); err != nil {
				return err
			}
		}
		for i := range next {
			if err := tx.Save(&next[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// record keeps the hours as they are when something happens to them.
func record(tx *gorm.DB, employeeNo, monday, action, target string, lines []model.TimesheetLine, reason, actor string) error {
	details := make([]string, 0, len(lines))
	for _, line := range lines {
		details = append(details, strings.TrimSpace(fmt.Sprintf("%s %s %s %s", line.WorkDate, line.Target, hoursText(line.HalfHours), line.Note)))
	}
	slices.Sort(details)
	return tx.Create(&model.TimesheetEvent{EmployeeNo: employeeNo, WeekStart: monday, Action: action, Target: target, Detail: strings.Join(details, "\n"), Reason: reason, Actor: actor}).Error
}

// Reviewer decides on submitted hours: a project manager on the timesheet
// page, or an administrator when Admin is not 0.
type Reviewer struct {
	EmployeeNo string
	Admin      uint
}

func (r Reviewer) name() string {
	if r.Admin != 0 {
		return fmt.Sprintf("admin:%d", r.Admin)
	}
	return r.EmployeeNo
}

// may reports whether the reviewer decides on this line. Nobody confirms
// their own hours on the timesheet page.
func (r Reviewer) may(line model.TimesheetLine, projects map[uint]model.Project) bool {
	return r.Admin != 0 || line.EmployeeNo != r.EmployeeNo && line.Category == model.CategoryProject && projects[line.ProjectID].ManagerNo == r.EmployeeNo
}

type ReviewDay struct {
	Date  string  `json:"date"`
	Hours float64 `json:"hours"`
	Note  string  `json:"note"`
}

// ReviewItem is what one person booked on one target in one week.
type ReviewItem struct {
	EmployeeNo string      `json:"employeeNo"`
	Name       string      `json:"name"`
	Monday     string      `json:"monday"`
	Target     string      `json:"target"`
	Label      string      `json:"label"`
	Status     string      `json:"status"`
	Hours      float64     `json:"hours"`
	Days       []ReviewDay `json:"days"`
	// NeedsAdmin marks hours that no project manager can confirm.
	NeedsAdmin bool `json:"needsAdmin"`
}

// Reviews lists submitted hours, or confirmed ones that can still be returned.
func (s *Service) Reviews(r Reviewer, status string) ([]ReviewItem, error) {
	if !slices.Contains(counted, status) {
		return nil, invalid("状态不正确")
	}
	b, err := loadBook(s.db, r.EmployeeNo)
	if err != nil {
		return nil, err
	}
	people, err := s.people(s.db)
	if err != nil {
		return nil, err
	}
	query := s.db.Where("status = ?", status)
	if status == model.LineConfirmed { // older ones are looked up in the export
		query = query.Where("work_date >= ?", s.now().In(beijing).AddDate(0, 0, -62).Format(dateLayout))
	}
	var lines []model.TimesheetLine
	if err := query.Order("work_date, employee_no, target").Find(&lines).Error; err != nil {
		return nil, err
	}
	items, index := []ReviewItem{}, map[string]int{}
	for _, line := range lines {
		if b.locked[line.WorkDate[:7]] || !r.may(line, b.projects) {
			continue
		}
		monday := mondayOf(line.WorkDate)
		key := line.EmployeeNo + "|" + monday + "|" + line.Target
		i, ok := index[key]
		if !ok {
			i = len(items)
			index[key] = i
			items = append(items, ReviewItem{
				EmployeeNo: line.EmployeeNo, Name: people[line.EmployeeNo].Name, Monday: monday,
				Target: line.Target, Label: b.label(lineTarget(line)), Status: status,
				NeedsAdmin: line.Category != model.CategoryProject || b.projects[line.ProjectID].ManagerNo == line.EmployeeNo,
			})
		}
		items[i].Hours += hoursOf(line.HalfHours)
		items[i].Days = append(items[i].Days, ReviewDay{Date: line.WorkDate, Hours: hoursOf(line.HalfHours), Note: line.Note})
	}
	return items, nil
}

type ReviewInput struct {
	Action string `json:"action"` // confirm or return
	Reason string `json:"reason"`
	Items  []struct {
		EmployeeNo string `json:"employeeNo"`
		Monday     string `json:"monday"`
		Target     string `json:"target"`
		// Hours is the total that the reviewer saw.
		Hours float64 `json:"hours"`
	} `json:"items"`
	Status string `json:"status"` // of the items that the reviewer saw
}

// Review confirms or returns all items or none.
func (s *Service) Review(r Reviewer, in ReviewInput) error {
	if len(in.Items) == 0 || len(in.Items) > 200 {
		return invalid("每次处理 1 到 200 条")
	}
	next := model.LineConfirmed
	switch in.Action {
	case "confirm":
		if in.Status != model.LineSubmitted {
			return invalid("只能确认已提交的工时")
		}
		in.Reason = ""
	case "return":
		if !slices.Contains(counted, in.Status) {
			return invalid("状态不正确")
		}
		if err := text(&in.Reason, "退回原因", 200, true); err != nil {
			return err
		}
		next = model.LineReturned
	default:
		return invalid("操作不正确")
	}
	return s.write(func(tx *gorm.DB) error {
		b, err := loadBook(tx, r.EmployeeNo)
		if err != nil {
			return err
		}
		now := s.now()
		for _, item := range in.Items {
			days, err := weekDays(item.Monday)
			if err != nil {
				return err
			}
			var found []model.TimesheetLine
			if err := tx.Where("employee_no = ? AND target = ? AND status = ? AND work_date BETWEEN ? AND ?", item.EmployeeNo, item.Target, in.Status, days[0], days[6]).Find(&found).Error; err != nil {
				return err
			}
			lines, half, ids := []model.TimesheetLine{}, 0, []uint{}
			for _, line := range found {
				if b.locked[line.WorkDate[:7]] {
					continue
				}
				if !r.may(line, b.projects) {
					return invalid("你不能处理这条工时")
				}
				lines, half, ids = append(lines, line), half+line.HalfHours, append(ids, line.ID)
			}
			if len(lines) == 0 || hoursOf(half) != item.Hours {
				return invalid("工时已有变化，请刷新后再处理")
			}
			if err := record(tx, item.EmployeeNo, days[0], in.Action, item.Target, lines, in.Reason, r.name()); err != nil {
				return err
			}
			if err := tx.Model(&model.TimesheetLine{}).Where("id IN ?", ids).Updates(map[string]any{"status": next, "return_reason": in.Reason, "decided_at": now, "decided_by": r.name()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// PersonWeek is how far one person is with one week, in hours.
type PersonWeek struct {
	EmployeeNo string  `json:"employeeNo"`
	Name       string  `json:"name"`
	Department string  `json:"department"`
	Draft      float64 `json:"draft"` // also returned hours
	Submitted  float64 `json:"submitted"`
	Confirmed  float64 `json:"confirmed"`
}

// Progress lists everyone enabled and everyone with hours in the week.
func (s *Service) Progress(monday string) ([]PersonWeek, error) {
	if monday == "" {
		monday = mondayOf(s.today())
	}
	days, err := weekDays(monday)
	if err != nil {
		return nil, err
	}
	return s.progress(s.db, days[0], days[6])
}

func (s *Service) progress(tx *gorm.DB, from, to string) ([]PersonWeek, error) {
	var people []model.Person
	if err := tx.Order("department, employee_no").Find(&people).Error; err != nil {
		return nil, err
	}
	var sums []struct {
		EmployeeNo, Status string
		Half               int
	}
	if err := tx.Model(&model.TimesheetLine{}).Select("employee_no, status, SUM(half_hours) AS half").Where("work_date BETWEEN ? AND ?", from, to).Group("employee_no, status").Scan(&sums).Error; err != nil {
		return nil, err
	}
	hours := map[string]map[string]float64{}
	for _, sum := range sums {
		if hours[sum.EmployeeNo] == nil {
			hours[sum.EmployeeNo] = map[string]float64{}
		}
		hours[sum.EmployeeNo][sum.Status] = hoursOf(sum.Half)
	}
	rows := []PersonWeek{}
	for _, person := range people {
		h := hours[person.EmployeeNo]
		if h == nil && !person.Enabled {
			continue
		}
		rows = append(rows, PersonWeek{EmployeeNo: person.EmployeeNo, Name: person.Name, Department: person.Department, Draft: h[model.LineDraft] + h[model.LineReturned], Submitted: h[model.LineSubmitted], Confirmed: h[model.LineConfirmed]})
	}
	return rows, nil
}
