// Package shortage holds the ERP data that the shortage analysis reads. It is
// kept in memory only and never stored in the platform's database.
package shortage

import (
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Qty is a quantity in millionths, so that adding quantities is exact.
type Qty int64

const (
	qtyScale = 1_000_000
	// maxQty leaves room to add up millions of the largest quantities.
	maxQty = 1_000_000_000_000
)

var qtyPattern = regexp.MustCompile(`^[+-]?[0-9]{1,30}(\.[0-9]{1,30})?([eE][+-]?[0-9]{1,3})?$`)

// Units returns a whole number of units.
func Units(n int64) Qty { return Qty(n * qtyScale) }

// ParseQty reads a decimal number and rounds it to millionths.
func ParseQty(text string) (Qty, error) {
	text = strings.TrimSpace(text)
	if !qtyPattern.MatchString(text) {
		return 0, errors.New("数量不正确")
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok || new(big.Rat).Abs(value).Cmp(big.NewRat(maxQty/qtyScale, 1)) > 0 {
		return 0, errors.New("数量不正确")
	}
	scaled, _ := new(big.Int).SetString(value.Mul(value, big.NewRat(qtyScale, 1)).FloatString(0), 10)
	return Qty(scaled.Int64()), nil
}

func (q Qty) String() string {
	text := big.NewRat(int64(q), qtyScale).FloatString(6)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}

func (q Qty) MarshalJSON() ([]byte, error) { return []byte(q.String()), nil }

func (q *Qty) UnmarshalJSON(raw []byte) (err error) {
	*q, err = ParseQty(string(raw))
	return err
}

// Date is a calendar day in China, counted in days so that dates can be
// compared and subtracted. Zero means that there is no date.
type Date int

const secondsPerDay = 24 * 60 * 60

var chinaTime = time.FixedZone("Asia/Shanghai", 8*60*60)

// DateOf returns the day in China at a moment.
func DateOf(moment time.Time) Date {
	year, month, day := moment.In(chinaTime).Date()
	return Date(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / secondsPerDay)
}

// ParseDate reads a day written as 2027-01-04.
func ParseDate(text string) (Date, error) {
	moment, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return 0, errors.New("日期不正确，格式应为 2027-01-04")
	}
	return Date(moment.Unix() / secondsPerDay), nil
}

func (d Date) AddDays(days int) Date { return d + Date(days) }

func (d Date) String() string {
	if d == 0 {
		return ""
	}
	return time.Unix(int64(d)*secondsPerDay, 0).UTC().Format(time.DateOnly)
}

func (d Date) MarshalJSON() ([]byte, error) { return []byte(strconv.Quote(d.String())), nil }

func (d *Date) UnmarshalJSON(raw []byte) (err error) {
	if string(raw) == `""` {
		*d = 0
		return nil
	}
	*d, err = ParseDate(strings.Trim(string(raw), `"`))
	return err
}
