package hr

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

const (
	employeeFlow = "hr_employee"
	// archiveAfterDays leaves time to settle expenses and loans.
	archiveAfterDays = 30
)

// employeeSync keeps one Kingdee employee for every person at work, with one
// assignment to the current department and position. Names and job numbers must
// not get into its messages.
type employeeSync struct{ fields FieldMap }

func employeeKey(userID int64) string { return strconv.FormatInt(userID, 10) }

func (e Employee) key() string { return employeeKey(e.UserID) }

func (e Employee) position() Position {
	return Position{DepartmentOID: e.DepartmentOID, PositionOID: e.PositionOID}
}

// assignmentKey is the Beisen ID of the current assignment in Kingdee.
func (e Employee) assignmentKey() string { return e.key() + ":" + e.position().key() }

func (s employeeSync) flow() hub.Flow {
	return hub.Flow{
		Name: employeeFlow, Title: "北森员工同步", Interval: interval, Poll: s.poll,
		Steps: []hub.Step{
			{Name: "save", Title: "保存员工", Run: s.save},
			{Name: "audit", Title: "审核并启用员工", Run: s.audit},
			{Name: "assign", Title: "新任岗", Run: s.assign},
			{Name: "release", Title: "停用旧任岗", Run: s.release},
			{Name: "account", Title: "离职：停用登录账号", Run: s.account},
			{Name: "archive", Title: "离职：停用员工档案", Run: s.archive},
		},
	}
}

// poll lists everybody at work today. Whoever this flow has seen before and is
// not on that list is asked for by ID: only a clear answer that the person has
// left starts the steps for leaving.
func (s employeeSync) poll(ctx context.Context, p *hub.PollRun) error {
	client, err := p.Beisen()
	if err != nil {
		return err
	}
	now := time.Now()
	organizations, err := organizationTree(ctx, client, s.fields.CompanyTypes, now)
	if err != nil {
		return err
	}
	employees, err := client.Employees(ctx, now, false)
	if err != nil {
		return err
	}
	departmentOf := departmentFinder(organizations, s.fields.CompanyTypes)
	var items []hub.SnapshotItem
	present := map[string]bool{}
	working := map[string]bool{} // the statuses of people at work
	for _, person := range employees {
		if slices.Contains(s.fields.LeftStatuses, person.Status) {
			return transport.WithClass(transport.ClassConnection, fmt.Errorf("configuration_error: 在职名单里有人的状态是 %s，但 leftStatuses 把它当作离职，请核对", person.Status))
		}
		if person.Status != "" {
			working[person.Status] = true
		}
		e := Employee{
			UserID: person.UserID, Number: person.JobNumber, Name: person.Name, Active: true,
			DepartmentOID: departmentOf(person.DepartmentOID), PositionOID: person.PositionOID,
		}
		if !person.StartDate.IsZero() {
			e.StartDate = person.StartDate.Format(time.DateOnly)
		}
		present[e.key()] = true
		items = append(items, hub.SnapshotItem{BizKey: e.key(), State: hub.SourceActive, Payload: e})
	}

	known, err := p.Known(hub.SourceActive, hub.SourceInactive, hub.SourceMissing)
	if err != nil {
		return err
	}
	var absent []int64
	for _, key := range known {
		if present[key] {
			continue
		}
		userID, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return err
		}
		absent = append(absent, userID)
	}
	records, err := client.Employments(ctx, absent, true)
	if err != nil {
		return err
	}
	byUser := make(map[int64]beisen.Employment, len(records))
	for _, record := range records {
		byUser[record.UserID] = record
	}
	for _, userID := range absent {
		record, found := byUser[userID]
		if found && working[record.Status] {
			continue // changed between the two queries, or moved out of the root organization
		}
		e, state := s.absentee(userID, record, found, now)
		items = append(items, hub.SnapshotItem{BizKey: e.key(), State: state, Payload: e})
	}
	return p.EmitSnapshot(items)
}

// absentee decides about somebody who is not at work.
func (s employeeSync) absentee(userID int64, record beisen.Employment, found bool, now time.Time) (Employee, hub.SourceState) {
	e := Employee{UserID: userID}
	switch {
	case !found:
		e.Problem = Missing
	case !slices.Contains(s.fields.LeftStatuses, record.Status):
		e.Problem, e.Status = StatusUnknown, record.Status
	case record.LastWorkDate.IsZero():
		e.Problem = LeaveDate
	default:
		year, month, day := now.In(transport.ChinaTime).Date()
		today := time.Date(year, month, day, 0, 0, 0, 0, transport.ChinaTime)
		e.AccountDue = today.After(record.LastWorkDate)
		e.ArchiveDue = !today.Before(record.LastWorkDate.AddDate(0, 0, archiveAfterDays))
		return e, hub.SourceInactive
	}
	return e, hub.SourceMissing
}

func (s employeeSync) open(x *hub.Exec) (e Employee, client *kingdee.HTTPClient, fields FormFields, err error) {
	client, fields, err = open(x, &e, s.fields.Employee)
	return e, client, fields, err
}

// save creates the employee or brings the name up to date.
func (s employeeSync) save(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	switch e.Problem {
	case Missing:
		return hub.Manual("source_missing", "北森查不到这个人；金蝶没有停用，请人工核对")
	case StatusUnknown:
		return hub.Manual("status_unknown", fmt.Sprintf("这个人不在在职名单，人员状态 %q 还没有确认是不是离职；金蝶没有停用，请人工核对", e.Status))
	case LeaveDate:
		return hub.Manual("source_invalid", "北森显示已离职，但没有最后工作日；金蝶没有停用")
	}
	if !e.Active {
		return nil // the last steps are for people who have left
	}
	item, err := findBySource(ctx, client, fields, e.key())
	if err != nil {
		return err
	}
	note, err := restoreAudit(ctx, client, fields, item)
	if err != nil {
		return err
	}
	switch {
	case e.Number == "":
		return hub.Manual("source_invalid", "北森没有填工号"+note)
	case e.Name == "":
		return hub.Manual("source_invalid", "北森没有填姓名"+note)
	case e.DepartmentOID == 0:
		return hub.Manual("source_invalid", "这个人在北森不属于任何部门"+note)
	case e.PositionOID == "":
		return hub.Manual("source_invalid", "北森未填职位，金蝶任岗必须有岗位"+note)
	}
	department, _, err := s.workplace(ctx, client, fields.SourceField, e)
	if err != nil {
		return err
	}
	if item == nil {
		return s.create(ctx, x, client, fields, e, department.Org)
	}
	if err := x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, kingdee.Ref{ID: item.ID, Number: item.Number}); err != nil {
		return err
	}
	if !strings.EqualFold(cmp.Or(item.StaffNumber, item.Number), e.Number) {
		return hub.Manual("number_changed", fmt.Sprintf("北森的工号与金蝶员工（内码 %s）的编号不同；改编号会影响已有单据，请人工处理%s", item.ID, note))
	}
	if item.Name == e.Name {
		return nil
	}
	if err := setStatus(ctx, client, fields, *item, true); err != nil {
		return err
	}
	return change(ctx, client, fields, *item, map[string]string{fields.NameField: e.Name})
}

// workplace returns the department and the position in Kingdee, or waits until
// their own flows have finished them.
func (s employeeSync) workplace(ctx context.Context, client *kingdee.HTTPClient, sourceField string, e Employee) (department, position Item, err error) {
	department, err = usable(ctx, client, s.fields.Department.WithSource(sourceField), departmentKey(e.DepartmentOID), "所在部门")
	if err != nil {
		return department, position, err
	}
	position, err = usable(ctx, client, s.fields.Position.WithSource(sourceField), e.position().key(), "岗位")
	return department, position, err
}

// create refuses when Kingdee has the job number already.
func (s employeeSync) create(ctx context.Context, x *hub.Exec, client *kingdee.HTTPClient, fields FormFields, e Employee, org string) error {
	numberFields := []string{fields.NumberField}
	if fields.StaffNumberField != "" {
		numberFields = append(numberFields, fields.StaffNumberField)
	}
	model := map[string]any{}
	maps.Copy(model, fields.CreateDefaults)
	for _, field := range numberFields {
		same, err := Load(ctx, client, fields, equals(field, e.Number))
		if err != nil {
			return err
		}
		if len(same) > 0 && same[0].SourceID != "" {
			return hub.Manual("target_exists", fmt.Sprintf("金蝶已有相同工号的员工（内码 %s），写的是另一个北森 ID %s，请核对是不是同一个人", same[0].ID, same[0].SourceID))
		}
		if len(same) > 0 {
			return hub.Manual("target_exists", fmt.Sprintf("金蝶已有相同工号的员工（内码 %s），但没有写北森 ID；请先运行 hr-check --compare 对照", same[0].ID))
		}
		setField(model, field, e.Number)
	}
	setField(model, fields.NameField, e.Name)
	for _, field := range []string{fields.CreateOrgField, fields.UseOrgField} {
		if field != "" {
			setField(model, field, org)
		}
	}
	ref, _, err := client.Create(ctx, kingdee.CreateRequest{Form: fields.form(), ExternalField: fields.SourceField, ExternalNo: e.key(), Model: model})
	if err != nil {
		return err
	}
	return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, ref)
}

func (s employeeSync) audit(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	if !e.Active {
		return auditClosed(ctx, client, fields, e.key())
	}
	if err := audit(ctx, client, fields, e.key()); err != nil {
		return err
	}
	return activate(ctx, client, fields, e.key())
}

// assign gives the employee the current assignment. It comes before release, so
// that a failure in between leaves one assignment too many and never none.
func (s employeeSync) assign(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil || !e.Active {
		return err
	}
	assignment := s.fields.Assignment.WithSource(fields.SourceField)
	item, err := findBySource(ctx, client, assignment, e.assignmentKey())
	if err != nil {
		return err
	}
	if item == nil {
		if err := s.createAssignment(ctx, client, fields, assignment, e); err != nil {
			return err
		}
	}
	if err := audit(ctx, client, assignment, e.assignmentKey()); err != nil {
		return err
	}
	return activate(ctx, client, assignment, e.assignmentKey())
}

func (s employeeSync) createAssignment(ctx context.Context, client *kingdee.HTTPClient, fields, assignment FormFields, e Employee) error {
	employee, err := mustFind(ctx, client, fields, e.key())
	if err != nil {
		return err
	}
	department, position, err := s.workplace(ctx, client, fields.SourceField, e)
	if err != nil {
		return err
	}
	existing, err := Load(ctx, client, assignment, equals(assignment.EmployeeField, employee.Number))
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.SourceID == "" && !item.Disabled && item.DepartmentNumber == department.Number && item.PositionNumber == position.Number {
			return hub.Manual("target_exists", fmt.Sprintf("金蝶已有同一部门和岗位的任岗（内码 %s），但没有写北森 ID %s，请先填上", item.ID, e.assignmentKey()))
		}
	}
	model := map[string]any{}
	maps.Copy(model, assignment.CreateDefaults)
	setField(model, assignment.EmployeeField, employee.Number)
	setField(model, assignment.DepartmentField, department.Number)
	setField(model, assignment.PositionField, position.Number)
	setField(model, assignment.OrgField, department.Org)
	setField(model, assignment.CreateOrgField, department.Org)
	if assignment.NameField != "" {
		setField(model, assignment.NameField, e.Name)
	}
	if assignment.StartDateField != "" && e.StartDate != "" {
		setField(model, assignment.StartDateField, e.StartDate)
	}
	_, _, err = client.Create(ctx, kingdee.CreateRequest{Form: assignment.form(), ExternalField: assignment.SourceField, ExternalNo: e.assignmentKey(), Model: model})
	return err
}

// ownAssignments returns the enabled assignments that this flow created, and
// how many others are enabled.
func (s employeeSync) ownAssignments(ctx context.Context, client *kingdee.HTTPClient, assignment FormFields, e Employee, employee Item) (own []Item, others int, err error) {
	items, err := Load(ctx, client, assignment, equals(assignment.EmployeeField, employee.Number))
	for _, item := range items {
		switch {
		case item.Disabled:
		case strings.HasPrefix(item.SourceID, e.key()+":"):
			own = append(own, item)
		default:
			others++
		}
	}
	return own, others, err
}

// release switches off the assignments of former departments and positions.
// Those somebody entered by hand stay.
func (s employeeSync) release(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil || !e.Active {
		return err
	}
	employee, err := mustFind(ctx, client, fields, e.key())
	if err != nil {
		return err
	}
	assignment := s.fields.Assignment.WithSource(fields.SourceField)
	own, others, err := s.ownAssignments(ctx, client, assignment, e, *employee)
	if err != nil {
		return err
	}
	for _, item := range own {
		if item.SourceID == e.assignmentKey() {
			continue
		}
		if err := setStatus(ctx, client, assignment, item, false); err != nil {
			return err
		}
	}
	if others > 0 {
		x.Note(fmt.Sprintf("还有 %d 条不是平台建立的任岗在启用，平台不会停用，请人工核对", others))
	}
	return nil
}

// account switches off the login of somebody who has left. A person has to do
// it when it is not clear which user that is, or Kingdee refuses.
func (s employeeSync) account(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil || !e.AccountDue {
		return err
	}
	employee, err := findBySource(ctx, client, fields, e.key())
	if err != nil {
		return err
	}
	if employee == nil {
		x.Note("金蝶没有这个员工，不用处理")
		return nil
	}
	form := s.fields.User
	users, err := Load(ctx, client, form, equals(form.EmployeeField, employee.Number))
	if err != nil {
		return err
	}
	enabled := slices.DeleteFunc(slices.Clone(users), func(user Item) bool { return user.Disabled })
	const byHand = "请管理员在金蝶手工禁用这个人的账号，再点“重试”"
	switch {
	case len(users) == 0:
		x.Note(fmt.Sprintf("没有找到与员工（内码 %s）关联的金蝶用户；如果有账号，要手工禁用", employee.ID))
		return nil
	case len(enabled) == 0:
		return nil
	case len(enabled) > 1:
		return hub.Manual("account_unclear", fmt.Sprintf("有 %d 个启用的金蝶用户关联这个员工（内码 %s），%s", len(enabled), employee.ID, byHand))
	case enabled[0].Name != employee.Name:
		return hub.Manual("account_unclear", fmt.Sprintf("金蝶用户（内码 %s）与员工（内码 %s）的名称不同，不能确定是同一个人，%s", enabled[0].ID, employee.ID, byHand))
	}
	err = setStatus(ctx, client, form, enabled[0], false)
	if refused(err) {
		return hub.Manual("account_refused", fmt.Sprintf("金蝶不允许集成用户禁用用户（内码 %s），%s", enabled[0].ID, byHand))
	}
	return err
}

// archive switches off the employee and the assignments of this flow.
func (s employeeSync) archive(ctx context.Context, x *hub.Exec) error {
	e, client, fields, err := s.open(x)
	if err != nil || !e.ArchiveDue {
		return err
	}
	employee, err := findBySource(ctx, client, fields, e.key())
	if err != nil || employee == nil {
		return err
	}
	assignment := s.fields.Assignment.WithSource(fields.SourceField)
	own, _, err := s.ownAssignments(ctx, client, assignment, e, *employee)
	if err != nil {
		return err
	}
	for _, item := range own {
		if err := setStatus(ctx, client, assignment, item, false); err != nil {
			return err
		}
	}
	return setStatus(ctx, client, fields, *employee, false)
}
