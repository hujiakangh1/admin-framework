package beisen

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Code is a coded value that Beisen sends as a number, a string or null.
type Code string

func (c *Code) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) {
		*c = ""
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		*c = Code(strings.TrimSpace(text))
		return nil
	}
	var number json.Number
	if json.Unmarshal(raw, &number) != nil {
		return errors.New("invalid coded value")
	}
	*c = Code(number.String())
	return nil
}
