package feishu

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// Approval is one approval request that was approved.
type Approval struct {
	InstanceCode, SerialNumber string
	StartedAt, EndedAt         time.Time // zero when Feishu gives none
}

// Instance is the content of one approval request.
type Instance struct {
	Code, ApprovalCode, ApprovalName, SerialNumber string
	Status                                         string // as Feishu sends it, such as APPROVED
	Reverted                                       bool
	ApplicantOpenID, DepartmentID                  string
	EndedAt                                        time.Time // zero while it is not finished
	// Reverting or changing an approved request makes a new instance, which has
	// the code of the first one here.
	RevertedCode, ModifiedCode string
	Widgets                    []Widget
}

// Widget is one filled-in form field. Callers read Value by Type; the value of
// a fieldList is a list of rows, each a list of widgets.
type Widget struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"type"`
	Value   json.RawMessage `json:"value"`
	Ext     json.RawMessage `json:"ext"`
	OpenIDs []string        `json:"open_ids"` // contact fields only
	// Currency belongs to amount fields. Feishu does not document how an
	// approval states it, so any shape is kept.
	Currency json.RawMessage `json:"currency"`
}

// Definition is the form that an approval uses now.
type Definition struct {
	Name   string  `json:"name"`
	Active bool    `json:"active"`
	Fields []Field `json:"fields"`
}

type Field struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Required bool    `json:"required"`
	Children []Field `json:"children,omitempty"` // fieldList only
}

const detailTable = "fieldList"

// UnmarshalJSON reads the columns of a detail table from children or, as
// Feishu documents them, from value.
func (f *Field) UnmarshalJSON(raw []byte) error {
	type plain Field
	var field struct {
		plain
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &field); err != nil {
		return err
	}
	*f = Field(field.plain)
	if f.Type == detailTable && len(f.Children) == 0 && len(field.Value) > 0 {
		return json.Unmarshal(field.Value, &f.Children)
	}
	return nil
}

// millis is a time in milliseconds that Feishu sends as a string. Empty and 0
// are the zero time.
type millis time.Time

func (m *millis) UnmarshalJSON(raw []byte) error {
	*m = millis{}
	text := string(bytes.Trim(bytes.TrimSpace(raw), `"`))
	if text == "" || text == "null" {
		return nil
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return errors.New("invalid time value")
	}
	if value != 0 {
		*m = millis(time.UnixMilli(value))
	}
	return nil
}
