package hr

import (
	"cmp"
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

const (
	departmentFlow = "hr_department"
	// maxDepth ends the way up when Kingdee's data has a circle.
	maxDepth = 30
)

// Flows lists the flows from Beisen to Kingdee.
func Flows() []hub.Flow {
	s := departmentSync{DefaultFields()}
	return []hub.Flow{{
		Name: departmentFlow, Title: "北森部门同步", Interval: 30 * time.Minute, Poll: s.poll,
		Steps: []hub.Step{
			{Name: "save", Title: "保存", Run: s.save},
			{Name: "audit", Title: "审核", Run: s.audit},
			{Name: "status", Title: "启用或停用", Run: s.status},
		},
	}}
}

type departmentSync struct{ fields FieldMap }

func departmentKey(oid int64) string { return strconv.FormatInt(oid, 10) }

// poll reads the whole organization tree as of today, so that a change planned
// for later is not carried out early.
func (s departmentSync) poll(ctx context.Context, p *hub.PollRun) error {
	client, err := p.Beisen()
	if err != nil {
		return err
	}
	organizations, err := client.Organizations(ctx, time.Now())
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(organizations, func(o beisen.Organization) bool { return slices.Contains(s.fields.CompanyTypes, o.BroadType) }) {
		return transport.WithClass(transport.ClassConnection, errors.New("configuration_error: 北森组织里没有 companyTypes 指定的机构，请核对组织大类代码"))
	}
	known, err := p.Known()
	if err != nil {
		return err
	}
	var items []hub.SnapshotItem
	listed := map[string]bool{}
	for _, d := range Departments(organizations, s.fields.CompanyTypes) {
		state := hub.SourceActive
		if !d.Active {
			state = hub.SourceInactive
		}
		key := departmentKey(d.OID)
		listed[key] = true
		items = append(items, hub.SnapshotItem{BizKey: key, State: state, Payload: d})
	}
	for _, key := range known {
		if listed[key] {
			continue
		}
		oid, err := strconv.ParseInt(key, 10, 64)
		if err != nil {
			return err
		}
		items = append(items, hub.SnapshotItem{BizKey: key, State: hub.SourceMissing, Payload: Department{OID: oid, Problem: Missing}})
	}
	return p.EmitSnapshot(items)
}

// open returns what every step needs. It does not call Kingdee.
func (s departmentSync) open(x *hub.Exec) (d Department, client *kingdee.HTTPClient, fields FormFields, err error) {
	if err = x.Decode(&d); err != nil {
		return d, nil, fields, err
	}
	if client, err = x.Kingdee(); err != nil {
		return d, nil, fields, err
	}
	sourceField, err := client.BeisenIDField()
	return d, client, s.fields.Department.WithSource(sourceField), err
}

// save creates the department or brings its name and parent up to date.
func (s departmentSync) save(ctx context.Context, x *hub.Exec) error {
	d, client, fields, err := s.open(x)
	if err != nil || !d.Active && d.Problem != Missing {
		return err // the status step switches it off
	}
	item, err := findBySource(ctx, client, fields, departmentKey(d.OID))
	if err != nil {
		return err
	}
	// An interrupted change can have left the document without its audit. That
	// comes first: every way out below would leave it like that.
	note := ""
	if item != nil && !item.Audited {
		switch err := submitAndAudit(ctx, client, fields, item.ID); {
		case err == nil:
			item.Audited = true
		case refused(err):
			note = "。金蝶里这个部门未审核，请一并处理"
		default:
			return err
		}
	}
	switch {
	case d.Problem == Missing:
		return hub.Manual("source_missing", "北森查不到这个部门，或它已改成虚拟组织、机构；金蝶没有停用"+note)
	case d.Problem == ParentMissing:
		return hub.Manual("parent_missing", "北森没有返回上级部门"+note)
	case d.Name == "":
		return hub.Manual("source_invalid", "北森部门没有名称"+note)
	}
	org, err := x.FirstMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeBeisen, d.Companies, integrationModel.SystemTypeKingdee)
	if err != nil {
		return err
	}
	if item != nil {
		if err := x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, kingdee.Ref{ID: item.ID, Number: item.Number}); err != nil {
			return err
		}
		if !strings.EqualFold(item.Org, org) {
			return hub.Manual("organization_changed", fmt.Sprintf("部门在金蝶属于组织 %s，按北森应属于 %s；金蝶部门不能换组织，请人工处理%s", item.Org, org, note))
		}
	}
	parentNumber := ""
	if d.ParentOID != 0 {
		if parentNumber, err = usableParent(ctx, client, fields, d.ParentOID, org, item); err != nil {
			return err
		}
	}
	if item == nil {
		return s.create(ctx, x, client, fields, d, org, parentNumber)
	}
	values := map[string]string{}
	if item.Name != d.Name {
		values[fields.NameField] = d.Name
	}
	if item.ParentNumber != parentNumber {
		values[fields.ParentField] = parentNumber
	}
	if len(values) == 0 {
		return nil
	}
	if err := setStatus(ctx, client, fields, *item, true); err != nil {
		return err
	}
	return change(ctx, client, fields, *item, values)
}

// usableParent returns the parent's number in Kingdee, or waits until item can
// be put under it. item is nil for a new department.
func usableParent(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, oid int64, org string, item *Item) (string, error) {
	wait := func(reason string) error {
		return hub.Wait(fmt.Sprintf("上级部门 %d 还没有同步完成：%s", oid, reason))
	}
	parents, err := bySource(ctx, client, fields, departmentKey(oid))
	switch {
	case err != nil:
		return "", err
	case len(parents) == 0:
		return "", wait("金蝶里没有")
	case len(parents) > 1:
		return "", wait("金蝶有多条资料写了它的北森 ID")
	}
	parent := parents[0]
	switch {
	case !strings.EqualFold(parent.Org, org):
		return "", wait(fmt.Sprintf("在金蝶属于组织 %s，应为 %s", parent.Org, org))
	case parent.Disabled:
		return "", wait("金蝶里已禁用")
	case !parent.Audited:
		return "", wait("金蝶里未审核")
	case item == nil || item.ParentNumber == parent.Number:
		return parent.Number, nil
	}
	// When departments change places, the parent has to move away first.
	above := parent
	for range maxDepth {
		if above.ParentNumber == "" {
			break
		}
		if strings.EqualFold(above.ParentNumber, item.Number) {
			return "", wait("在金蝶里还是这个部门的下级")
		}
		next, err := Load(ctx, client, fields, equals(fields.NumberField, above.ParentNumber)+" AND "+equals(fields.OrgField, org))
		if err != nil {
			return "", err
		}
		if len(next) != 1 {
			break
		}
		above = next[0]
	}
	return parent.Number, nil
}

// create refuses when Kingdee seems to have the department already: a second one
// is hard to remove once it is used.
func (s departmentSync) create(ctx context.Context, x *hub.Exec, client *kingdee.HTTPClient, fields FormFields, d Department, org, parentNumber string) error {
	number := cmp.Or(d.Code, "BS"+departmentKey(d.OID))
	same, err := Load(ctx, client, fields, equals(fields.NumberField, number)+" AND "+equals(fields.OrgField, org))
	if err != nil {
		return err
	}
	if len(same) > 0 && same[0].SourceID != "" {
		return hub.Manual("target_exists", fmt.Sprintf("金蝶组织 %s 里编码 %s 已被另一个部门使用（北森 ID %s，内码 %s），请先改掉其中一个编码", org, number, same[0].SourceID, same[0].ID))
	}
	if len(same) > 0 {
		return hub.Manual("target_exists", fmt.Sprintf("金蝶组织 %s 已有编码为 %s 的部门（内码 %s），但没有写这个北森 ID；请先运行 hr-check --compare 对照", org, number, same[0].ID))
	}
	sameName, err := Load(ctx, client, fields, equals(fields.NameField, d.Name)+" AND "+equals(fields.OrgField, org))
	if err != nil {
		return err
	}
	for _, item := range sameName {
		if item.SourceID == "" && !item.Disabled && item.ParentNumber == parentNumber {
			return hub.Manual("target_exists", fmt.Sprintf("金蝶组织 %s 的同一上级下已有同名部门（编码 %s，内码 %s），但没有写北森 ID；请先运行 hr-check --compare 对照", org, item.Number, item.ID))
		}
	}
	model := map[string]any{}
	maps.Copy(model, fields.CreateDefaults)
	setField(model, fields.NumberField, number)
	setField(model, fields.NameField, d.Name)
	setField(model, fields.OrgField, org)
	setField(model, fields.CreateOrgField, org)
	if parentNumber != "" {
		setField(model, fields.ParentField, parentNumber)
	}
	ref, _, err := client.Create(ctx, kingdee.CreateRequest{Form: fields.form(), ExternalField: fields.SourceField, ExternalNo: departmentKey(d.OID), Model: model})
	if err != nil {
		return err
	}
	return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, fields.Form, ref)
}

func (s departmentSync) audit(ctx context.Context, x *hub.Exec) error {
	d, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	if d.Active {
		return audit(ctx, client, fields, departmentKey(d.OID))
	}
	// A closed department may have to wait for its staff; an interrupted change
	// must not leave it without its audit meanwhile.
	item, err := findBySource(ctx, client, fields, departmentKey(d.OID))
	if err != nil || item == nil || item.Audited || item.Disabled {
		return err
	}
	if err := submitAndAudit(ctx, client, fields, item.ID); !refused(err) {
		return err
	}
	return nil // it is about to be switched off anyway
}

// status switches the department on, or off once nothing uses it any more.
func (s departmentSync) status(ctx context.Context, x *hub.Exec) error {
	d, client, fields, err := s.open(x)
	if err != nil {
		return err
	}
	if d.Active {
		item, err := mustFind(ctx, client, fields, departmentKey(d.OID))
		if err != nil {
			return err
		}
		return setStatus(ctx, client, fields, *item, true)
	}
	item, err := findBySource(ctx, client, fields, departmentKey(d.OID))
	if err != nil || item == nil || item.Disabled {
		return err
	}
	children, err := inUse(ctx, client, fields, fields.ParentField, *item)
	if err != nil {
		return err
	}
	assignments, err := inUse(ctx, client, s.fields.Assignment, s.fields.Assignment.DepartmentField, *item)
	if err != nil {
		return err
	}
	if children+assignments > 0 {
		return hub.Wait(fmt.Sprintf("还有 %d 个下级部门、%d 条任岗没有停用", children, assignments))
	}
	return setStatus(ctx, client, fields, *item, false)
}

// inUse counts the enabled documents whose field refers to the department.
// Another organization can have its own department with the same number.
func inUse(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, field string, department Item) (int, error) {
	items, err := Load(ctx, client, fields, equals(field, department.Number))
	count := 0
	for _, item := range items {
		if !item.Disabled && strings.EqualFold(item.Org, department.Org) {
			count++
		}
	}
	return count, err
}
