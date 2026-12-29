package approval

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"gorm.io/gorm"
)

// Directory is the Feishu address book.
type Directory interface {
	EmployeeNumber(ctx context.Context, openID string) (string, error)
	DepartmentName(ctx context.Context, departmentID string) (string, error)
}

// namedForms are the Kingdee forms that a name or a code can be looked up in.
var namedForms = map[string]struct {
	title  string
	fields hr.FormFields
}{
	KindExpenseItem: {"费用项目", namedFields("BD_Expense", "FEXPID")},
	KindSupplier:    {"供应商", namedFields("BD_Supplier", "FSupplierId")},
	KindDepartment:  {"部门", hr.DefaultFields().Department},
	KindCustomer:    {"客户", namedFields("BD_Customer", "FCUSTID")},
	KindMaterial:    {"物料", namedFields("BD_MATERIAL", "FMATERIALID")},
}

// creditCodeField holds the unified social credit code of a customer. Like the
// presets, it has not been checked against a real account.
const creditCodeField = "FSOCIALCRECODE"

var creditCodePattern = regexp.MustCompile(`^[0-9A-HJ-NPQRTUWXY]{18}$`)

func namedFields(form, key string) hr.FormFields {
	return hr.FormFields{Form: form, KeyField: key, NumberField: "FNumber", NameField: "FName", StatusField: "FForbidStatus", DocumentStatusField: "FDocumentStatus"}
}

type lookup struct {
	code, name string
	problem    *Problem
}

type baseData struct {
	mappings  *integration.KingdeeLingxingMappingService
	directory Directory
	kingdee   hr.Querier
	known     map[string]lookup // by what was asked for
}

// NewBaseData looks codes up for one approval. It remembers the answers, so
// that the rows of a detail table do not ask again; it is not safe for
// concurrent use.
func NewBaseData(db *gorm.DB, directory Directory, kingdee hr.Querier) BaseData {
	return &baseData{mappings: integration.NewKingdeeLingxingMappingService(db), directory: directory, kingdee: kingdee, known: map[string]lookup{}}
}

// remember keeps the answer of a lookup that did not fail.
func (b *baseData) remember(question string, look func() (lookup, error)) (lookup, error) {
	if answer, ok := b.known[question]; ok {
		return answer, nil
	}
	answer, err := look()
	if err != nil {
		return lookup{}, err
	}
	b.known[question] = answer
	return answer, nil
}

// refused reports the error code of a request that Feishu turned down for this
// one person or department. Other errors concern the connection or the moment.
func refused(err error) (int, bool) {
	var classified *transport.Error
	if errors.As(err, &classified) && classified.Class == transport.ClassRejected {
		return classified.Code, true
	}
	return 0, false
}

func (b *baseData) Employee(ctx context.Context, openID string) (string, *Problem, error) {
	answer, err := b.remember("employee "+openID, func() (lookup, error) {
		number, err := b.directory.EmployeeNumber(ctx, openID)
		if code, ok := refused(err); ok {
			return lookup{problem: &Problem{CodeEmployeeMissing, fmt.Sprintf("飞书不提供这个员工的资料（错误码 %d），可能已离职，或不在应用的通讯录权限范围（飞书用户 %s）", code, openID)}}, nil
		}
		if err == nil && number == "" {
			return lookup{problem: &Problem{CodeEmployeeMissing, fmt.Sprintf("读不到员工的工号：飞书里没有填写，或应用没有 contact:user.employee_number:read 权限（飞书用户 %s）", openID)}}, nil
		}
		return lookup{code: number}, err
	})
	return answer.code, answer.problem, err
}

func (b *baseData) PostedDepartment(ctx context.Context, employeeCode string) (string, *Problem, error) {
	answer, err := b.remember("posting "+employeeCode, func() (lookup, error) {
		assignment := hr.DefaultFields().Assignment
		postings, err := hr.Load(ctx, b.kingdee, assignment, assignment.EmployeeField+" = "+kingdee.Quote(employeeCode))
		if err != nil {
			return lookup{}, err
		}
		var codes []string
		for _, posting := range postings {
			if !posting.Disabled && posting.DepartmentNumber != "" {
				codes = append(codes, posting.DepartmentNumber)
			}
		}
		switch codes = distinct(codes); len(codes) {
		case 1:
			return lookup{code: codes[0]}, nil
		case 0:
			return lookup{problem: &Problem{CodeDepartmentMissing, fmt.Sprintf("员工 %s 在金蝶没有启用的任岗，不知道属于哪个部门", employeeCode)}}, nil
		}
		return lookup{problem: &Problem{CodeDepartmentMissing, fmt.Sprintf("员工 %s 在金蝶的任岗属于多个部门（%s），不知道用哪一个", employeeCode, strings.Join(codes, "、"))}}, nil
	})
	return answer.code, answer.problem, err
}

func (b *baseData) Named(ctx context.Context, kind, name string) (string, *Problem, error) {
	answer, err := b.remember(kind+" "+name, func() (lookup, error) {
		code, err := b.mapped(kind, name)
		if err != nil || code != "" {
			return lookup{code: code}, err
		}
		if kind == KindCustomer || kind == KindMaterial {
			return b.byCode(ctx, kind, name)
		}
		return b.byName(ctx, kind, name, "")
	})
	return answer.code, answer.problem, err
}

func (b *baseData) Department(ctx context.Context, openDepartmentID string) (string, string, *Problem, error) {
	answer, err := b.remember("department ID "+openDepartmentID, func() (lookup, error) {
		code, err := b.mapped(KindDepartment, openDepartmentID)
		if err != nil || code != "" {
			return lookup{code: code}, err
		}
		name, err := b.directory.DepartmentName(ctx, openDepartmentID)
		if code, ok := refused(err); ok {
			return lookup{problem: &Problem{CodeMappingMissing, fmt.Sprintf("飞书不提供部门 %s 的名称（错误码 %d）。请把它加入应用的通讯录权限范围，或%s", openDepartmentID, code, addMappingHint(KindDepartment, openDepartmentID))}}, nil
		}
		if err != nil {
			return lookup{}, err
		}
		if code, err = b.mapped(KindDepartment, name); err != nil || code != "" {
			return lookup{code: code, name: name}, err
		}
		answer, err := b.byName(ctx, KindDepartment, name, fmt.Sprintf("（只对应这一个飞书部门时填 %s）", openDepartmentID))
		answer.name = name
		return answer, err
	})
	return answer.code, answer.name, answer.problem, err
}

// mapped returns "" when there is no active mapping.
func (b *baseData) mapped(kind, source string) (string, error) {
	code, err := b.mappings.FindRequiredMapping(kind, integrationModel.SystemTypeFeishu, source, integrationModel.SystemTypeKingdee, integration.DefaultProfileID)
	if errors.Is(err, integration.ErrMappingMissing) {
		return "", nil
	}
	return code, err
}

// addMappingHint tells a person which mapping to add.
func addMappingHint(kind, source string) string {
	return fmt.Sprintf("在“基础资料映射”中新增：类型 %s，来源系统 飞书，来源编码 %s", namedForms[kind].title, source)
}

// byName finds the one usable record with exactly this name. Rows with the same
// code are one record that several organizations use.
func (b *baseData) byName(ctx context.Context, kind, name, note string) (lookup, error) {
	form := namedForms[kind]
	items, err := hr.Load(ctx, b.kingdee, form.fields, form.fields.NameField+" = "+kingdee.Quote(name))
	if err != nil {
		return lookup{}, err
	}
	var codes []string
	for _, item := range items {
		// The database may ignore upper and lower case; names have to be equal.
		if item.Name == name && item.Audited && !item.Disabled && item.Number != "" {
			codes = append(codes, item.Number)
		}
	}
	hint := "请" + addMappingHint(kind, name) + note
	switch codes = distinct(codes); len(codes) {
	case 1:
		return lookup{code: codes[0]}, nil
	case 0:
		return lookup{problem: &Problem{CodeMappingMissing, fmt.Sprintf("金蝶里没有叫“%s”的%s（须已审核、未禁用）。%s", name, form.title, hint)}}, nil
	}
	return lookup{problem: &Problem{CodeTargetRepeated, fmt.Sprintf("金蝶里有多个%s叫“%s”（%s）。%s", form.title, name, strings.Join(codes, "、"), hint)}}, nil
}

// byCode finds a customer by its credit code, or a customer or material by its
// Kingdee code. Names are not used: a wrong customer or product is worse than
// one that a person has to add.
func (b *baseData) byCode(ctx context.Context, kind, value string) (lookup, error) {
	form := namedForms[kind]
	fields, by, credit := form.fields, "编码", strings.ToUpper(value)
	byCredit := kind == KindCustomer && creditCodePattern.MatchString(credit)
	if byCredit {
		fields.NameField, by, value = creditCodeField, "统一社会信用代码", credit
	} else {
		fields.NameField = fields.NumberField
	}
	items, err := hr.Load(ctx, b.kingdee, fields, fields.NameField+" = "+kingdee.Quote(value))
	if err != nil {
		return lookup{}, err
	}
	var codes []string
	for _, item := range items {
		same := item.Name == value || byCredit && strings.EqualFold(strings.TrimSpace(item.Name), value)
		if same && item.Audited && !item.Disabled && item.Number != "" {
			codes = append(codes, item.Number)
		}
	}
	switch codes = distinct(codes); len(codes) {
	case 1:
		return lookup{code: codes[0]}, nil
	case 0:
		return lookup{problem: &Problem{CodeMappingMissing, fmt.Sprintf("金蝶里没有%s是“%s”的%s（须已审核、未禁用）。平台不按名称查找。请在金蝶建好后重试，或%s", by, value, form.title, addMappingHint(kind, value))}}, nil
	}
	return lookup{problem: &Problem{CodeTargetRepeated, fmt.Sprintf("金蝶里有多个%s的%s是“%s”（%s）。请%s", form.title, by, value, strings.Join(codes, "、"), addMappingHint(kind, value))}}, nil
}

func distinct(codes []string) []string {
	slices.Sort(codes)
	return slices.Compact(codes)
}
