package hr

import (
	"context"
	"errors"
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

const positionFlow = "hr_position"

// positionSync keeps one Kingdee position for every Beisen position in every
// department where somebody holds it.
type positionSync struct{ fields FieldMap }

func (s positionSync) flow() hub.Flow {
	return hub.Flow{
		Name: positionFlow, Title: "北森岗位同步", Interval: interval, Poll: s.poll,
		Steps: []hub.Step{
			{Name: "save", Title: "保存", Run: s.save},
			{Name: "audit", Title: "审核", Run: s.audit},
			{Name: "status", Title: "启用或停用", Run: s.status},
		},
	}
}

// Key is the business key and the Beisen ID in Kingdee.
func (p Position) Key() string { return departmentKey(p.DepartmentOID) + ":" + p.PositionOID }

func parsePositionKey(key string) (p Position, err error) {
	department, position, found := strings.Cut(key, ":")
	if !found {
		return p, fmt.Errorf("invalid position key %q", key)
	}
	p.PositionOID = position
	p.DepartmentOID, err = strconv.ParseInt(department, 10, 64)
	return p, err
}

// poll lists the positions in use today. One that nobody holds any more stays
// as it is, because it may just be vacant, until Beisen closes the position or
// its department. It comes back when Beisen opens both again.
func (s positionSync) poll(ctx context.Context, p *hub.PollRun) error {
	client, err := p.Beisen()
	if err != nil {
		return err
	}
	today := time.Now()
	organizations, err := organizationTree(ctx, client, s.fields.CompanyTypes, today)
	if err != nil {
		return err
	}
	employees, err := client.Employees(ctx, today, false)
	if err != nil {
		return err
	}
	known, err := p.Known()
	if err != nil {
		return err
	}
	closed, err := p.Known(hub.SourceInactive)
	if err != nil {
		return err
	}
	positions := UsedPositions(organizations, employees, s.fields.CompanyTypes)
	used := map[string]bool{}
	var oids []string
	held := len(positions)
	for _, position := range positions {
		used[position.Key()] = true
		oids = append(oids, position.PositionOID)
	}
	for _, key := range slices.Concat(known, closed) {
		if used[key] {
			continue
		}
		position, err := parsePositionKey(key)
		if err != nil {
			return err
		}
		positions = append(positions, position)
		oids = append(oids, position.PositionOID)
	}
	details, err := client.Positions(ctx, oids)
	if err != nil {
		return err
	}
	if held > 0 && len(details) == 0 {
		return transport.WithClass(transport.ClassTransient, errors.New("incomplete_response: 北森没有返回任何职位资料"))
	}
	byOID := make(map[string]beisen.Position, len(details))
	for _, detail := range details {
		byOID[detail.OID] = detail
	}
	departments := map[int64]hub.SourceState{} // none when Beisen does not list it
	for _, d := range Departments(organizations, s.fields.CompanyTypes) {
		departments[d.OID] = hub.SourceInactive
		if d.Active {
			departments[d.OID] = hub.SourceActive
		}
	}
	var items []hub.SnapshotItem
	for _, position := range positions {
		detail, found := byOID[position.PositionOID]
		position.Name = detail.Name
		state := hub.SourceActive
		switch {
		case position.Active && !found:
			position.Problem = Missing
		case position.Active:
		case found && !detail.Active || departments[position.DepartmentOID] == hub.SourceInactive:
			state = hub.SourceInactive
		case found && departments[position.DepartmentOID] == hub.SourceActive && slices.Contains(closed, position.Key()):
			position.Active = true
		default:
			continue
		}
		items = append(items, hub.SnapshotItem{BizKey: position.Key(), State: state, Payload: position})
	}
	return p.EmitSnapshot(items)
}

func (s positionSync) open(x *hub.Exec) (p Position, client *kingdee.HTTPClient, fields FormFields, err error) {
	client, fields, err = open(x, &p, s.fields.Position)
	return p, client, fields, err
}

// save creates the position or brings its name and department up to date.
func (s positionSync) save(ctx context.Context, x *hub.Exec) error {
	p, client, fields, err := s.open(x)
	if err != nil || !p.Active {
		return err // the status step switches it off
	}
	item, err := findBySource(ctx, client, fields, p.Key())
	if err != nil {
		return err
	}
	note, err := restoreAudit(ctx, client, fields, item)
	if err != nil {
		return err
	}
	switch {
	case p.Problem == Missing:
		return hub.Manual("source_missing", "有员工使用这个职位，但北森查不到它；如果已没有人使用，可以忽略"+note)
	case p.Name == "":
		return hub.Manual("source_invalid", "北森职位没有名称"+note)
	}
	department, err := usable(ctx, client, s.fields.Department.WithSource(fields.SourceField), departmentKey(p.DepartmentOID), "所在部门")
	if err != nil {
		return err
	}
	if item == nil {
		return s.create(ctx, x, client, fields, p, department)
	}
	if err := x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, kingdee.Ref{ID: item.ID, Number: item.Number}); err != nil {
		return err
	}
	if !strings.EqualFold(item.Org, department.Org) {
		return hub.Manual("organization_changed", fmt.Sprintf("岗位在金蝶属于组织 %s，它的部门属于 %s，请人工处理%s", item.Org, department.Org, note))
	}
	values := map[string]string{}
	if item.Name != p.Name {
		values[fields.NameField] = p.Name
	}
	if item.DepartmentNumber != department.Number {
		values[fields.DepartmentField] = department.Number
	}
	if len(values) == 0 {
		return nil
	}
	if err := setStatus(ctx, client, fields, *item, true); err != nil {
		return err
	}
	return change(ctx, client, fields, *item, values)
}

// create leaves the number to Kingdee. It refuses when the department seems to
// have the position already.
func (s positionSync) create(ctx context.Context, x *hub.Exec, client *kingdee.HTTPClient, fields FormFields, p Position, department Item) error {
	same, err := Load(ctx, client, fields, equals(fields.NameField, p.Name)+" AND "+equals(fields.DepartmentField, department.Number)+" AND "+equals(fields.OrgField, department.Org))
	if err != nil {
		return err
	}
	for _, item := range same {
		if item.SourceID == "" && !item.Disabled {
			return hub.Manual("target_exists", fmt.Sprintf("金蝶部门 %s 已有同名岗位（编码 %s，内码 %s），但没有写北森 ID，请先对照", department.Number, item.Number, item.ID))
		}
	}
	model := map[string]any{}
	maps.Copy(model, fields.CreateDefaults)
	setField(model, fields.NameField, p.Name)
	setField(model, fields.DepartmentField, department.Number)
	setField(model, fields.OrgField, department.Org)
	setField(model, fields.CreateOrgField, department.Org)
	ref, _, err := client.Create(ctx, kingdee.CreateRequest{Form: fields.form(), ExternalField: fields.SourceField, ExternalNo: p.Key(), Model: model})
	if err != nil {
		return err
	}
	return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, ref)
}

func (s positionSync) audit(ctx context.Context, x *hub.Exec) error {
	p, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	if p.Active {
		return audit(ctx, client, fields, p.Key())
	}
	return auditClosed(ctx, client, fields, p.Key())
}

// status switches the position on, or off once nobody is assigned to it.
func (s positionSync) status(ctx context.Context, x *hub.Exec) error {
	p, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	if p.Active {
		return activate(ctx, client, fields, p.Key())
	}
	item, err := findBySource(ctx, client, fields, p.Key())
	if err != nil || item == nil || item.Disabled {
		return err
	}
	assignments, err := inUse(ctx, client, s.fields.Assignment, s.fields.Assignment.PositionField, *item)
	if err != nil {
		return err
	}
	if assignments > 0 {
		return hub.Wait(fmt.Sprintf("还有 %d 条任岗没有停用", assignments))
	}
	return setStatus(ctx, client, fields, *item, false)
}
