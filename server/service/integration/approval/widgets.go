package approval

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	dateLayout = "2006-01-02"
	currency   = "CNY"
	// maxCents keeps sums far away from the limits of int64.
	maxCents = 1_000_000_000_000_000
)

var (
	// numberPattern bounds the length and the exponent, so that a number cannot
	// grow without limit when it is written out.
	numberPattern   = regexp.MustCompile(`^-?\d{1,40}(\.\d{1,20})?([eE][+-]?\d{1,2})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	jsonKeyPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
)

// texts reads a string or a list of strings, without the empty ones.
func texts(raw json.RawMessage) ([]string, bool) {
	var one string
	list := []string{}
	if len(raw) == 0 {
		return nil, true
	}
	if json.Unmarshal(raw, &one) == nil {
		list = append(list, one)
	} else if json.Unmarshal(raw, &list) != nil {
		return nil, false
	}
	for i := range list {
		list[i] = strings.TrimSpace(list[i])
	}
	return slices.DeleteFunc(list, func(text string) bool { return text == "" }), true
}

// blank reports whether nothing was filled in.
func blank(raw json.RawMessage) bool {
	list, ok := texts(raw)
	return ok && len(list) == 0
}

// number reads a JSON number, or a string that holds one, exactly.
func number(raw json.RawMessage) (*big.Rat, bool) {
	text := strings.TrimSpace(string(raw))
	if list, ok := texts(raw); ok && len(list) == 1 {
		text = list[0]
	}
	if !numberPattern.MatchString(text) {
		return nil, false
	}
	return new(big.Rat).SetString(text)
}

// cents reads an amount and rounds it to cents, half away from zero.
func cents(raw json.RawMessage) (int64, bool) {
	value, ok := number(raw)
	if !ok {
		return 0, false
	}
	return roundCents(value)
}

func roundCents(value *big.Rat) (int64, bool) {
	value = new(big.Rat).Mul(value, big.NewRat(100, 1))
	twice := new(big.Int).Lsh(new(big.Int).Abs(value.Num()), 1)
	rounded := twice.Add(twice, value.Denom())
	rounded.Quo(rounded, new(big.Int).Lsh(value.Denom(), 1))
	if !rounded.IsInt64() || rounded.Int64() > maxCents {
		return 0, false
	}
	return int64(value.Sign()) * rounded.Int64(), true
}

// rate reads a tax rate in percent, with or without the sign. It refuses rates
// between 0 and 1: 0.13 most likely means 13 percent.
func rate(text string) (string, bool) {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(text), "%"), "％"))
	if !numberPattern.MatchString(text) {
		return "", false
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok || value.Cmp(big.NewRat(100, 1)) >= 0 || value.Sign() < 0 || value.Sign() > 0 && value.Cmp(big.NewRat(1, 1)) < 0 {
		return "", false
	}
	return plainNumber(value)
}

func formatCents(value int64) string {
	sign := ""
	if value < 0 {
		sign, value = "-", -value
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/100, value%100)
}

// plainNumber writes a number without an exponent and without extra zeros. It
// refuses more than 15 digits before the point: Feishu may send a double, which
// holds no more, so that the last digits of a long number could be wrong.
func plainNumber(value *big.Rat) (string, bool) {
	if new(big.Rat).Abs(value).Cmp(big.NewRat(1_000_000_000_000_000, 1)) >= 0 {
		return "", false
	}
	text := value.FloatString(10)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), "."), true
}

// date reads the day of a moment in China.
func date(raw json.RawMessage) (string, bool) {
	list, ok := texts(raw)
	if !ok || len(list) != 1 {
		return "", false
	}
	moment, err := time.Parse(time.RFC3339, list[0])
	if err != nil {
		return "", false
	}
	return moment.In(transport.ChinaTime).Format(dateLayout), true
}

// currencyOf finds the currency code in the places where Feishu may put it. It
// is empty when there is none.
func currencyOf(own, ext json.RawMessage) string {
	var inside struct {
		Currency json.RawMessage `json:"currency"`
	}
	_ = json.Unmarshal(unwrap(ext), &inside)
	for _, raw := range []json.RawMessage{own, inside.Currency} {
		if list, ok := texts(raw); ok && len(list) == 1 && currencyPattern.MatchString(list[0]) {
			return list[0]
		}
	}
	return ""
}

// unwrap returns the JSON inside a JSON string, or the value itself.
func unwrap(raw json.RawMessage) json.RawMessage {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return raw
	}
	text = strings.TrimSpace(text)
	if (strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")) && json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	return raw
}

// shape describes a value by its key names only, so that a format nobody has
// documented can be reported without showing what a person filled in.
func shape(raw json.RawMessage) string { return shapeWithin(raw, 4) }

func shapeWithin(raw json.RawMessage, depth int) string {
	raw = unwrap(raw)
	var value any
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return "空"
	}
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		return "number"
	}
	if depth == 0 {
		return "…"
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		if len(list) == 0 {
			return "[]"
		}
		return "[" + shapeWithin(list[0], depth-1) + "]"
	}
	var object map[string]json.RawMessage
	_ = json.Unmarshal(raw, &object)
	keys := make([]string, 0, len(object))
	for key, item := range object {
		if !jsonKeyPattern.MatchString(key) {
			key = "?"
		}
		if inner := shapeWithin(item, depth-1); strings.ContainsAny(inner, "{[") {
			key += ":" + inner
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return "{" + strings.Join(slices.Compact(keys), ",") + "}"
}
