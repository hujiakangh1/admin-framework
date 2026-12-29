// Package rdproject keeps R&D projects and the hours spent on them.
package rdproject

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
	settingID   = 1
)

var beijing = time.FixedZone("CST", 8*3600)

// Invalid is an error that is shown to the user as it is.
type Invalid string

func (e Invalid) Error() string { return string(e) }

func invalid(format string, args ...any) error { return Invalid(fmt.Sprintf(format, args...)) }

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, now: time.Now} }

func (s *Service) today() string { return s.now().In(beijing).Format(dateLayout) }

// write runs fn while no other write of this module runs.
func (s *Service) write(fn func(tx *gorm.DB) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.Setting{ID: settingID}).Error; err != nil {
			return err
		}
		var row model.Setting
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, settingID).Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

func checkDate(value, name string) error {
	if day, err := time.Parse(dateLayout, value); err != nil || day.Format(dateLayout) != value {
		return invalid("%s要写成 2026-12-29 的形式", name)
	}
	return nil
}

func checkMonth(value string) error {
	if month, err := time.Parse(monthLayout, value); err != nil || month.Format(monthLayout) != value {
		return invalid("月份要写成 2026-12 的形式")
	}
	return nil
}

// text trims a value and checks its length.
func text(value *string, name string, limit int, required bool) error {
	*value = strings.TrimSpace(*value)
	if required && *value == "" {
		return invalid("请填写%s", name)
	}
	if utf8.RuneCountInString(*value) > limit {
		return invalid("%s最多 %d 个字", name, limit)
	}
	return nil
}

func halves(hours float64) (int, error) {
	twice := hours * 2
	if math.IsNaN(twice) || math.Abs(twice) > 48 || twice != math.Trunc(twice) {
		return 0, invalid("工时要以 0.5 小时为单位，每天最多 24 小时")
	}
	return int(twice), nil
}

func hoursOf(half int) float64 { return float64(half) / 2 }

func hoursText(half int) string { return strconv.FormatFloat(hoursOf(half), 'f', -1, 64) + " 小时" }

func lockedMonths(tx *gorm.DB) (map[string]bool, error) {
	var months []string
	if err := tx.Model(&model.MonthLock{}).Pluck("month", &months).Error; err != nil {
		return nil, err
	}
	locked := make(map[string]bool, len(months))
	for _, month := range months {
		locked[month] = true
	}
	return locked, nil
}

func isLocked(tx *gorm.DB, date string) (bool, error) {
	locked, err := lockedMonths(tx)
	return locked[date[:7]], err
}

// timeline answers which value a project had on a day.
type timeline map[uint]map[string][]model.ProjectPhase

func loadTimeline(tx *gorm.DB, projectIDs ...uint) (timeline, error) {
	query := tx.Order("effective_from")
	if len(projectIDs) > 0 {
		query = query.Where("project_id IN ?", projectIDs)
	}
	var phases []model.ProjectPhase
	if err := query.Find(&phases).Error; err != nil {
		return nil, err
	}
	result := timeline{}
	for _, phase := range phases {
		if result[phase.ProjectID] == nil {
			result[phase.ProjectID] = map[string][]model.ProjectPhase{}
		}
		kinds := result[phase.ProjectID]
		kinds[phase.Kind] = append(kinds[phase.Kind], phase)
	}
	return result, nil
}

// at returns "" for a day before the project starts.
func (t timeline) at(projectID uint, kind, date string) string {
	value := ""
	for _, phase := range t[projectID][kind] {
		if phase.EffectiveFrom > date {
			break
		}
		value = phase.Value
	}
	return value
}

func (t timeline) latest(projectID uint, kind string) model.ProjectPhase {
	phases := t[projectID][kind]
	if len(phases) == 0 {
		return model.ProjectPhase{}
	}
	return phases[len(phases)-1]
}

// PersonInput adds a person or replaces the one with the same number.
type PersonInput struct {
	EmployeeNo string `json:"employeeNo"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Enabled    bool   `json:"enabled"`
}

func (s *Service) People() ([]model.Person, error) {
	people := []model.Person{}
	return people, s.db.Order("enabled DESC, employee_no").Find(&people).Error
}

// SavePeople saves all of them or none.
func (s *Service) SavePeople(inputs []PersonInput, operator uint) error {
	if len(inputs) == 0 || len(inputs) > 500 {
		return invalid("每次保存 1 到 500 人")
	}
	seen := map[string]bool{}
	rows := make([]model.Person, 0, len(inputs))
	for i, in := range inputs {
		for _, err := range []error{
			text(&in.EmployeeNo, "工号", 64, true),
			text(&in.Name, "姓名", 64, true),
			text(&in.Department, "部门", 64, true),
		} {
			if err != nil {
				return invalid("第 %d 人：%s", i+1, err)
			}
		}
		if seen[in.EmployeeNo] {
			return invalid("第 %d 人：工号 %s 重复", i+1, in.EmployeeNo)
		}
		seen[in.EmployeeNo] = true
		rows = append(rows, model.Person{EmployeeNo: in.EmployeeNo, Name: in.Name, Department: in.Department, Enabled: in.Enabled, UpdatedBy: operator})
	}
	return s.write(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "employee_no"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "department", "enabled", "updated_by", "updated_at"}),
		}).Create(&rows).Error
	})
}

func (s *Service) people(tx *gorm.DB) (map[string]model.Person, error) {
	var people []model.Person
	if err := tx.Find(&people).Error; err != nil {
		return nil, err
	}
	byNo := make(map[string]model.Person, len(people))
	for _, person := range people {
		byNo[person.EmployeeNo] = person
	}
	return byNo, nil
}

func (s *Service) BenefitDepartments() ([]string, error) { return benefits(s.db) }

func benefits(tx *gorm.DB) ([]string, error) {
	var row model.Setting
	err := tx.First(&row, settingID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && row.BenefitDepartments == "" {
		return []string{}, nil
	}
	return strings.Split(row.BenefitDepartments, "\n"), err
}

func (s *Service) SaveBenefitDepartments(names []string, operator uint) error {
	if len(names) > 50 {
		return invalid("受益部门最多 50 个")
	}
	clean := []string{}
	for _, name := range names {
		if err := text(&name, "部门名称", 50, true); err != nil {
			return err
		}
		if strings.ContainsAny(name, "\r\n") {
			return invalid("部门名称不能换行")
		}
		if slices.Contains(clean, name) {
			return invalid("受益部门“%s”重复", name)
		}
		clean = append(clean, name)
	}
	return s.write(func(tx *gorm.DB) error {
		return tx.Model(&model.Setting{ID: settingID}).Updates(map[string]any{"benefit_departments": strings.Join(clean, "\n"), "updated_by": operator}).Error
	})
}
