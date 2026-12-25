package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// externalNoLookupLimit leaves room for near matches: Kingdee's database
// usually compares text without case, so one number can match several rows.
const externalNoLookupLimit = 10

// Form names a Kingdee form and the fields holding a document's internal ID
// and number. Bills use FID and FBillNo, the defaults; base data differs per
// form, e.g. FMATERIALID and FNumber for materials.
type Form struct{ ID, KeyField, NumberField string }

// Ref identifies one saved Kingdee document.
type Ref struct{ ID, Number string }

// CreateRequest creates a document. ExternalNo is the source system's number;
// it is stored in ExternalField and prevents duplicates.
type CreateRequest struct {
	Form          Form
	ExternalField string
	ExternalNo    string
	Model         map[string]any
}

// UpdateRequest changes the listed Fields of one document. To change entry
// rows, list the entry and its changed fields, and give every row its entry
// ID: Kingdee adds a row without one as a new row.
type UpdateRequest struct {
	Form   Form
	ID     string
	Fields []string
	Model  map[string]any
}

func invalidRequest(format string, args ...any) error {
	return transport.WithClass(transport.ClassRejected, fmt.Errorf("configuration_error: "+format, args...))
}

func (f Form) normalize() (Form, error) {
	if f.KeyField == "" {
		f.KeyField = "FID"
	}
	if f.NumberField == "" {
		f.NumberField = "FBillNo"
	}
	if strings.TrimSpace(f.ID) == "" {
		return f, invalidRequest("kingdee form is required")
	}
	if !transport.ValidFieldKey(f.KeyField) || !transport.ValidFieldKey(f.NumberField) {
		return f, invalidRequest("kingdee form %s has an invalid key or number field", f.ID)
	}
	return f, nil
}

// FindByExternalNo returns nil only when it is certain that no document carries
// exactly this external number, because Create then saves one. It returns a
// rejected error when several do.
func (c *HTTPClient) FindByExternalNo(ctx context.Context, form Form, field, value string) (*Ref, error) {
	form, err := form.normalize()
	if err != nil {
		return nil, err
	}
	value = strings.TrimSpace(value)
	if !transport.ValidFieldKey(field) || value == "" {
		return nil, invalidRequest("kingdee %s needs an external number and a valid field for it", form.ID)
	}
	query := BillQuery{FormID: form.ID, FieldKeys: form.KeyField + "," + form.NumberField + "," + field, FilterString: field + " = " + quote(value)}
	rows, err := c.queryPage(ctx, query, 0, externalNoLookupLimit, "kingdee "+form.ID+" lookup")
	if err != nil {
		return nil, err
	}
	unreadable := transport.WithClass(lostReply(false), fmt.Errorf("invalid_response: kingdee %s lookup returned an unexpected response", form.ID))
	if rows == nil { // a JSON null, not an empty list
		return nil, unreadable
	}
	var found *Ref
	for _, row := range rows {
		if len(row) != 3 {
			return nil, unreadable
		}
		if rawString(row, 2) != value {
			continue
		}
		ref := Ref{ID: cellString(row, 0), Number: cellString(row, 1)}
		if found != nil && found.ID != ref.ID {
			return nil, transport.WithClass(transport.ClassRejected, fmt.Errorf("remote_error: kingdee %s has several documents with external number %s: %s, %s", form.ID, value, found.Number, ref.Number))
		}
		found = &ref
	}
	if found == nil && len(rows) >= externalNoLookupLimit {
		return nil, transport.WithClass(transport.ClassRejected, fmt.Errorf("remote_error: kingdee %s has too many external numbers similar to %s to tell whether it exists", form.ID, value))
	}
	return found, nil
}

// rawString keeps the spaces cellString trims.
func rawString(row []any, i int) string {
	if s, ok := cell(row, i).(string); ok {
		return s
	}
	return cellString(row, i)
}

// Create saves a new document unless one with the external number exists. When
// the outcome of the save is unknown it looks once more, and returns an
// unknown error only if the document still cannot be found.
func (c *HTTPClient) Create(ctx context.Context, req CreateRequest) (ref Ref, created bool, err error) {
	form, err := req.Form.normalize()
	if err != nil {
		return Ref{}, false, err
	}
	externalNo := strings.TrimSpace(req.ExternalNo)
	for key := range req.Model {
		if strings.EqualFold(key, form.KeyField) || strings.EqualFold(key, req.ExternalField) {
			return Ref{}, false, invalidRequest("kingdee %s model must not contain %s", form.ID, key)
		}
	}
	existing, err := c.FindByExternalNo(ctx, form, req.ExternalField, externalNo)
	if err != nil {
		return Ref{}, false, err
	}
	if existing != nil {
		return *existing, false, nil
	}

	model := maps.Clone(req.Model)
	if model == nil {
		model = map[string]any{}
	}
	model[form.KeyField] = "0"
	model[req.ExternalField] = externalNo
	operation := "kingdee " + form.ID + " save"
	ref, err = c.save(ctx, form.ID, safeSaveData(model), operation)
	if err == nil && (ref.ID == "" || ref.Number == "") {
		err = transport.WithClass(transport.ClassUnknown, fmt.Errorf("invalid_response: %s did not return the document's ID and number", operation))
	}
	if err == nil {
		return ref, true, nil
	}
	if transport.ClassOf(err) == transport.ClassUnknown {
		if found, lookupErr := c.FindByExternalNo(ctx, form, req.ExternalField, externalNo); lookupErr == nil && found != nil {
			return *found, true, nil
		}
	}
	return Ref{}, false, err
}

// ErrOtherDocument marks an update that did not reach the wanted document.
// Repeating it can create more.
var ErrOtherDocument = errors.New("check the form's key field")

// Update changes only req.Fields. It refuses an empty or zero ID, which
// Kingdee would save as a new document, and the number field, which Kingdee
// would renumber. A reply naming another document is an error.
func (c *HTTPClient) Update(ctx context.Context, req UpdateRequest) (Ref, error) {
	form, err := req.Form.normalize()
	if err != nil {
		return Ref{}, err
	}
	id := strings.TrimSpace(req.ID)
	if strings.Trim(id, "0") == "" {
		return Ref{}, invalidRequest("kingdee %s update needs the document's ID", form.ID)
	}
	if len(req.Fields) == 0 {
		return Ref{}, invalidRequest("kingdee %s update needs the fields to change", form.ID)
	}
	listed := map[string]bool{}
	for _, field := range req.Fields {
		if !transport.ValidFieldKey(field) || strings.EqualFold(field, form.NumberField) || strings.EqualFold(field, form.KeyField) {
			return Ref{}, invalidRequest("kingdee %s update cannot change field %q", form.ID, field)
		}
		listed[field] = true
	}
	for key := range req.Model {
		if !listed[key] {
			return Ref{}, invalidRequest("kingdee %s update has a value for unlisted field %q", form.ID, key)
		}
	}
	model := maps.Clone(req.Model)
	if model == nil {
		model = map[string]any{}
	}
	model[form.KeyField] = id
	data := safeSaveData(model)
	data["NeedUpDateFields"] = req.Fields
	ref, err := c.save(ctx, form.ID, data, "kingdee "+form.ID+" update")
	if err != nil {
		return Ref{}, err
	}
	if strings.Trim(ref.ID, "0") != "" && ref.ID != id {
		return Ref{}, transport.WithClass(transport.ClassRejected, fmt.Errorf("remote_error: kingdee %s update of ID %s changed or created ID %s (%s) instead; %w", form.ID, id, ref.ID, ref.Number, ErrOtherDocument))
	}
	ref.ID = id
	return ref, nil
}

// safeSaveData spells out the options whose Kingdee defaults are unsafe: by
// default a save deletes entry rows that are missing from the model and does
// not check base data codes.
func safeSaveData(model map[string]any) map[string]any {
	return map[string]any{
		"IsDeleteEntry":         false,
		"IsAutoSubmitAndAudit":  false,
		"IsVerifyBaseDataField": true,
		"ValidateFlag":          true,
		"Model":                 model,
	}
}

// save returns whatever ID and number Kingdee reported; either may be empty.
func (c *HTTPClient) save(ctx context.Context, formID string, data map[string]any, operation string) (Ref, error) {
	reply, err := c.invoke(ctx, "Save", operation, map[string]any{"formid": formID, "data": data})
	if err != nil {
		return Ref{}, err
	}
	status, ok := statusOf(reply)
	if !ok {
		return Ref{}, transport.WithClass(transport.ClassUnknown, fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
	}
	if !status.IsSuccess {
		return Ref{}, rejection(status, operation, true)
	}
	var result struct {
		Result struct {
			ID     any `json:"Id"`
			Number any `json:"Number"`
		} `json:"Result"`
	}
	decoder := json.NewDecoder(bytes.NewReader(reply))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return Ref{}, transport.WithClass(transport.ClassUnknown, fmt.Errorf("invalid_response: %s returned an unexpected response", operation))
	}
	values := []any{result.Result.ID, result.Result.Number}
	return Ref{ID: cellString(values, 0), Number: cellString(values, 1)}, nil
}
