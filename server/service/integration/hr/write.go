package hr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
)

func (f FormFields) form() kingdee.Form {
	return kingdee.Form{ID: f.Form, KeyField: f.KeyField, NumberField: f.NumberField}
}

func equals(field, value string) string { return field + " = " + kingdee.Quote(value) }

// bySource returns the documents with this Beisen ID; more than one is a mistake
// in Kingdee.
func bySource(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) ([]Item, error) {
	items, err := Load(ctx, client, fields, equals(fields.SourceField, sourceID))
	return slices.DeleteFunc(items, func(item Item) bool { return item.SourceID != sourceID }), err
}

// findBySource returns the only document with this Beisen ID, or nil.
func findBySource(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) (*Item, error) {
	items, err := bySource(ctx, client, fields, sourceID)
	switch {
	case err != nil || len(items) == 0:
		return nil, err
	case len(items) == 1:
		return &items[0], nil
	default:
		return nil, hub.Manual("target_repeated", fmt.Sprintf("金蝶有 %d 条资料写了同一个北森 ID %s，内码 %s、%s 等", len(items), sourceID, items[0].ID, items[1].ID))
	}
}

// mustFind is for the steps after the document was saved.
func mustFind(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) (*Item, error) {
	item, err := findBySource(ctx, client, fields, sourceID)
	if err == nil && item == nil {
		err = hub.Manual("target_missing", fmt.Sprintf("金蝶里找不到北森 ID 为 %s 的资料，可能已被删除，请核对后从头重做", sourceID))
	}
	return item, err
}

// setField writes a value under a field name as used in queries, where a dot
// leads into a related document. It returns the field to list as changed.
func setField(model map[string]any, field, value string) string {
	name, inner, related := strings.Cut(field, ".")
	if !related {
		model[name] = value
		return name
	}
	nested := map[string]any{}
	setField(nested, inner, value)
	model[name] = nested
	return name
}

// change saves new values by field name. Accounts can refuse changes to audited
// documents; then it takes the audit back, which the audit step repeats.
func change(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, item Item, values map[string]string) error {
	request := kingdee.UpdateRequest{Form: fields.form(), ID: item.ID, Model: map[string]any{}}
	for field, value := range values {
		request.Fields = append(request.Fields, setField(request.Model, field, value))
	}
	slices.Sort(request.Fields)
	_, err := client.Update(ctx, request)
	if !refused(err) || errors.Is(err, kingdee.ErrOtherDocument) {
		return err
	}
	err = client.UnAuditIDs(ctx, fields.form(), []string{item.ID})
	if refused(err) {
		return hub.Manual("target_in_use", fmt.Sprintf("金蝶不允许修改编码 %s 的资料，也不能反审核：%v", item.Number, err))
	}
	if err != nil {
		return err
	}
	if _, err = client.Update(ctx, request); err == nil {
		return nil
	}
	// When this fails for lack of a connection, the next run of the step
	// restores the audit first.
	if restoreErr := submitAndAudit(ctx, client, fields, item.ID); restoreErr != nil && refused(err) {
		return hub.Manual("audit_lost", fmt.Sprintf("编码 %s 的资料没有改成，并且现在未审核，请在金蝶里处理：%v", item.Number, err))
	}
	return err
}

func refused(err error) bool { return transport.ClassOf(err) == transport.ClassRejected }

func submitAndAudit(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, id string) error {
	if err := client.SubmitIDs(ctx, fields.form(), []string{id}); err != nil {
		return err
	}
	return client.AuditIDs(ctx, fields.form(), []string{id})
}

// restoreAudit ends an interrupted change, which can have left the document
// without its audit. That comes before everything else, because a step can end
// in many ways that would leave it like that. When Kingdee refuses, note is to
// be added to whatever the step reports.
func restoreAudit(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, item *Item) (note string, err error) {
	if item == nil || item.Audited {
		return "", nil
	}
	err = submitAndAudit(ctx, client, fields, item.ID)
	if refused(err) {
		return "。金蝶里这条资料未审核，请一并处理", nil
	}
	item.Audited = err == nil
	return "", err
}

// auditClosed is the audit step of something that is about to be switched off
// but may have to wait: an interrupted change must not leave it without its
// audit meanwhile.
func auditClosed(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) error {
	item, err := findBySource(ctx, client, fields, sourceID)
	if err != nil || item == nil || item.Disabled {
		return err
	}
	_, err = restoreAudit(ctx, client, fields, item)
	return err
}

func audit(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) error {
	item, err := mustFind(ctx, client, fields, sourceID)
	if err != nil || item.Audited {
		return err
	}
	return submitAndAudit(ctx, client, fields, item.ID)
}

// setStatus does nothing when the document already has the wanted status.
func setStatus(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, item Item, active bool) error {
	switch {
	case active == !item.Disabled:
		return nil
	case active:
		return client.Enable(ctx, fields.form(), []string{item.ID})
	default:
		return client.Forbid(ctx, fields.form(), []string{item.ID})
	}
}

// activate is the status step of something in use.
func activate(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, sourceID string) error {
	item, err := mustFind(ctx, client, fields, sourceID)
	if err != nil {
		return err
	}
	return setStatus(ctx, client, fields, *item, true)
}

// inUse counts the enabled documents whose field refers to target. Another
// organization can have its own document with the same number.
func inUse(ctx context.Context, client *kingdee.HTTPClient, fields FormFields, field string, target Item) (int, error) {
	items, err := Load(ctx, client, fields, equals(field, target.Number))
	count := 0
	for _, item := range items {
		if !item.Disabled && strings.EqualFold(item.Org, target.Org) {
			count++
		}
	}
	return count, err
}

// open decodes the payload and returns what every step needs. It does not call
// Kingdee.
func open(x *hub.Exec, payload any, fields FormFields) (*kingdee.HTTPClient, FormFields, error) {
	if err := x.Decode(payload); err != nil {
		return nil, fields, err
	}
	client, err := x.Kingdee()
	if err != nil {
		return nil, fields, err
	}
	sourceField, err := client.BeisenIDField()
	return client, fields.WithSource(sourceField), err
}
