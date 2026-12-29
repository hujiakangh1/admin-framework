package approval

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrInvalidForm marks a form that cannot be saved. Its text is for the person
// who edits the form.
var ErrInvalidForm = errors.New("审批表单不正确")

const maxNameLength = 255

var approvalCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Config says where each Kingdee field gets its value.
type Config struct {
	EntryKey string `json:"entryKey"`
	// DetailWidget is the detail table whose rows become entry rows. Without
	// one, the main form becomes a single row.
	DetailWidget string `json:"detailWidget"`
	// TotalWidget and DetailAmount are compared when both are set.
	TotalWidget  string  `json:"totalWidget"`
	DetailAmount string  `json:"detailAmount"`
	Fields       []Field `json:"fields"`
	// WidgetNames holds the names of the used widgets by ID, for messages.
	WidgetNames map[string]string `json:"widgetNames"`
}

// Field is one Kingdee field. A dot in Key leads into base data, such as
// FOrgID.FNumber.
type Field struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Entry    bool   `json:"entry"`
	Required bool   `json:"required"`
	Source   string `json:"source"`
	// Value is a widget ID, one of the Info values or the fixed value.
	Value string `json:"value"`
}

// name splits the key into the field and the part of its base data.
func (f Field) name() (field, property string) {
	field, property, _ = strings.Cut(f.Key, ".")
	return field, property
}

// configured tells whether the field has a source to read.
func (f Field) configured() bool {
	return f.Source == SourceDepartment || f.Source != SourceNone && strings.TrimSpace(f.Value) != ""
}

// Missing lists the titles of the required fields that have no source.
func (c Config) Missing() []string {
	var titles []string
	for _, field := range c.Fields {
		if field.Required && !field.configured() && !slices.Contains(titles, field.Title) {
			titles = append(titles, field.Title)
		}
	}
	return titles
}

func (c Config) requireComplete() error {
	if titles := c.Missing(); len(titles) > 0 {
		return invalidForm("必填字段还没有配置：%s", strings.Join(titles, "、"))
	}
	return nil
}

// Form is a saved approval form.
type Form struct {
	integrationModel.HubApprovalForm
	Config Config `json:"config"`
}

func invalidForm(format string, args ...any) error {
	return fmt.Errorf("%w：%s", ErrInvalidForm, fmt.Sprintf(format, args...))
}

// Validate checks the structure. A required field without a value is allowed,
// so that an unfinished form can be saved.
func (c Config) Validate() error {
	if !transport.ValidFieldKey(c.EntryKey) {
		return invalidForm("明细的标识不正确，须以 F 开头，只含字母、数字、下划线")
	}
	used := map[string]bool{strings.ToLower(c.EntryKey): true}
	entries := 0
	for _, field := range c.Fields {
		if err := field.validate(); err != nil {
			return err
		}
		name, _ := field.name()
		name = strings.ToLower(name)
		if field.Entry {
			entries++
			name = "entry." + name
		}
		if used[name] {
			return invalidForm("“%s”的标识 %s 重复", field.Title, field.Key)
		}
		used[name] = true
	}
	if entries == 0 {
		return invalidForm("明细至少要有一个字段")
	}
	return nil
}

// reservedFields are filled in by Kingdee or by the save itself.
var reservedFields = []string{"fid", "fbillno", "fentryid"}

func (f Field) validate() error {
	if strings.TrimSpace(f.Title) == "" {
		return invalidForm("标识为 %s 的字段没有名称", f.Key)
	}
	rule, known := kindRules[f.Kind]
	if !known {
		return invalidForm("“%s”的类型不正确", f.Title)
	}
	for part := range strings.SplitSeq(f.Key, ".") {
		if !transport.ValidFieldKey(part) {
			return invalidForm("“%s”的标识不正确，须以 F 开头，只含字母、数字、下划线", f.Title)
		}
	}
	name, _ := f.name()
	dots := strings.Count(f.Key, ".")
	switch {
	case dots > 1:
		return invalidForm("“%s”的标识不正确，最多一个点号", f.Title)
	case rule.baseData && dots == 0:
		return invalidForm("“%s”的标识缺少点号和属性，如 %s.FNumber", f.Title, f.Key)
	case !rule.baseData && dots == 1:
		return invalidForm("“%s”的标识应不带点号", f.Title)
	case slices.Contains(reservedFields, strings.ToLower(name)):
		return invalidForm("“%s”的标识 %s 由金蝶生成，不能填写", f.Title, f.Key)
	case f.Source != SourceNone && !slices.Contains(rule.sources, f.Source),
		f.Source == SourceApproval && f.Value != rule.info,
		(f.Source == SourceNone || f.Source == SourceDepartment) && f.Value != "":
		return invalidForm("“%s”的来源不正确", f.Title)
	case f.Kind == KindBool && f.Source == SourceFixed && f.Value != "" && f.Value != "true" && f.Value != "false":
		return invalidForm("“%s”只能填 true 或 false", f.Title)
	}
	return nil
}

func cleanApprovalCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if !approvalCodePattern.MatchString(code) {
		return "", invalidForm("审批定义代码只含字母、数字、横线和下划线，最多 64 个字符")
	}
	return code, nil
}

// SaveForm creates the form, or replaces the one with its ID. It does not
// change whether the form is on, or from when; SetEnabled does.
func SaveForm(db *gorm.DB, form Form, operatorID uint) (Form, error) {
	form.Name = strings.TrimSpace(form.Name)
	if form.Purpose != PurposeExpense && form.Purpose != PurposePayment {
		return Form{}, invalidForm("请选择用途")
	}
	approvalCode, err := cleanApprovalCode(form.ApprovalCode)
	if err != nil {
		return Form{}, err
	}
	form.ApprovalCode = approvalCode
	if utf8.RuneCountInString(form.Name) > maxNameLength {
		return Form{}, invalidForm("表单名称最多 %d 个字", maxNameLength)
	}
	if err := form.Config.Validate(); err != nil {
		return Form{}, err
	}
	config, err := json.Marshal(form.Config)
	if err != nil {
		return Form{}, err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		row := integrationModel.HubApprovalForm{}
		if form.ID != 0 {
			if err := lockForm(tx, form.ID, &row); err != nil {
				return err
			}
		}
		if row.StartAt != nil { // its approvals may have documents already
			switch {
			case row.Purpose != form.Purpose:
				return invalidForm("启用过的表单不能改用途，请新建一张")
			case row.ApprovalCode != form.ApprovalCode:
				return invalidForm("启用过的表单不能改审批定义代码，请新建一张")
			}
		}
		if row.Enabled {
			if err := form.Config.requireComplete(); err != nil {
				return err
			}
		}
		var same int64
		if err := tx.Model(&integrationModel.HubApprovalForm{}).Where("approval_code = ? AND id <> ?", form.ApprovalCode, form.ID).Count(&same).Error; err != nil {
			return err
		}
		if same > 0 {
			return invalidForm("这个审批定义代码已经配置过")
		}
		row.Purpose, row.ApprovalCode, row.Name = form.Purpose, form.ApprovalCode, form.Name
		row.Config, row.UpdatedBy = string(config), operatorID
		form.HubApprovalForm = row
		return tx.Save(&form.HubApprovalForm).Error
	})
	if err != nil {
		return Form{}, err
	}
	return form, nil
}

func lockForm(tx *gorm.DB, id uint, row *integrationModel.HubApprovalForm) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(row, id).Error
}

// EnableRequest switches a form on or off.
type EnableRequest struct {
	ID      uint `json:"id"`
	Enabled bool `json:"enabled"`
	// StartAt only counts when Enabled is set. Without it a form keeps the time
	// it had, and one that was never on starts now.
	StartAt *time.Time `json:"startAt"`
}

// SetEnabled switches a form on or off. Only approvals that end at or after
// its start time become documents.
func SetEnabled(db *gorm.DB, req EnableRequest, operatorID uint, now time.Time) (Form, error) {
	var form Form
	err := db.Transaction(func(tx *gorm.DB) error {
		var row integrationModel.HubApprovalForm
		if err := lockForm(tx, req.ID, &row); err != nil {
			return err
		}
		var err error
		if form, err = readForm(row); err != nil {
			return err
		}
		if req.Enabled {
			if err := form.Config.requireComplete(); err != nil {
				return err
			}
			switch {
			case req.StartAt != nil:
				form.StartAt = req.StartAt
			case form.StartAt == nil:
				form.StartAt = &now
			}
			startAt := form.StartAt.Truncate(time.Millisecond) // as stored
			form.StartAt = &startAt
		}
		form.Enabled, form.UpdatedBy = req.Enabled, operatorID
		return tx.Save(&form.HubApprovalForm).Error
	})
	if err != nil {
		return Form{}, err
	}
	return form, nil
}

func readForm(row integrationModel.HubApprovalForm) (Form, error) {
	form := Form{HubApprovalForm: row}
	if err := json.Unmarshal([]byte(row.Config), &form.Config); err != nil {
		return Form{}, fmt.Errorf("approval form %d has an unreadable configuration: %w", row.ID, err)
	}
	return form, nil
}

// findForm returns nil when there is no form for the approval code.
func findForm(db *gorm.DB, approvalCode string) (*Form, error) {
	var rows []integrationModel.HubApprovalForm
	if err := db.Where("approval_code = ?", approvalCode).Limit(1).Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	form, err := readForm(rows[0])
	return &form, err
}

// ListForms returns every form, the oldest first.
func ListForms(db *gorm.DB) ([]Form, error) {
	var rows []integrationModel.HubApprovalForm
	if err := db.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	forms := make([]Form, 0, len(rows))
	for _, row := range rows {
		form, err := readForm(row)
		if err != nil {
			return nil, err
		}
		forms = append(forms, form)
	}
	return forms, nil
}
