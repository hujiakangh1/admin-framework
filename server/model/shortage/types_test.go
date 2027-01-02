package shortage

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQtyIsExact(t *testing.T) {
	a, err := ParseQty("0.1")
	require.NoError(t, err)
	b, err := ParseQty("0.2")
	require.NoError(t, err)
	c, err := ParseQty("0.3")
	require.NoError(t, err)
	require.Equal(t, c, a+b)
	require.Equal(t, "0.3", (a + b).String())
}

func TestParseQty(t *testing.T) {
	for text, want := range map[string]string{
		"10.0000000000": "10", "1E+2": "100", " 5 ": "5", "-2.5": "-2.5", "0": "0",
		"0.3333333333": "0.333333", "1e-300": "0", "-0.000001": "-0.000001",
	} {
		got, err := ParseQty(text)
		require.NoError(t, err, text)
		require.Equal(t, want, got.String(), text)
	}
	for _, text := range []string{"", "1/3", "1e999", "abc", "NaN", "Inf", "0x10", "9999999999999"} {
		_, err := ParseQty(text)
		require.Error(t, err, text)
	}
}

func TestQtyJSON(t *testing.T) {
	raw, err := json.Marshal([]Qty{Units(60), Units(1) / 2})
	require.NoError(t, err)
	require.JSONEq(t, `[60,0.5]`, string(raw))
	var back []Qty
	require.NoError(t, json.Unmarshal(raw, &back))
	require.Equal(t, []Qty{Units(60), Units(1) / 2}, back)
}

func TestDate(t *testing.T) {
	day, err := ParseDate("2027-01-30")
	require.NoError(t, err)
	require.Equal(t, "2027-02-02", day.AddDays(3).String())
	require.EqualValues(t, 3, day.AddDays(3)-day)
	require.Less(t, day, day.AddDays(1))

	_, err = ParseDate("2027-02-30")
	require.Error(t, err)
	_, err = ParseDate("")
	require.Error(t, err)
}

func TestDateOfUsesBeijingDays(t *testing.T) {
	require.Equal(t, "2027-01-04", DateOf(time.Date(2027, 1, 4, 15, 59, 0, 0, time.UTC)).String())
	require.Equal(t, "2027-01-05", DateOf(time.Date(2027, 1, 4, 16, 0, 0, 0, time.UTC)).String())
}

func TestDateJSON(t *testing.T) {
	day, err := ParseDate("2027-01-04")
	require.NoError(t, err)
	raw, err := json.Marshal([]Date{day, 0})
	require.NoError(t, err)
	require.JSONEq(t, `["2027-01-04",""]`, string(raw))
	var back []Date
	require.NoError(t, json.Unmarshal(raw, &back))
	require.Equal(t, []Date{day, 0}, back)
	require.Error(t, json.Unmarshal([]byte(`["04/01/2027"]`), &back))
}
