package source

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

func date(t *testing.T, text string) shortage.Date {
	t.Helper()
	day, err := shortage.ParseDate(text)
	require.NoError(t, err)
	return day
}

func load(t *testing.T, source Source) *shortage.Snapshot {
	t.Helper()
	snapshot, err := source.Load(context.Background())
	require.NoError(t, err)
	require.NoError(t, snapshot.Validate())
	return snapshot
}

// dates collects every date in a value, so that a new field cannot be missed.
func dates(value reflect.Value) (found []shortage.Date) {
	switch {
	case value.Type() == reflect.TypeFor[shortage.Date]():
		return []shortage.Date{value.Interface().(shortage.Date)}
	case value.Kind() == reflect.Struct:
		for i := range value.NumField() {
			found = append(found, dates(value.Field(i))...)
		}
	case value.Kind() == reflect.Slice:
		for i := range value.Len() {
			found = append(found, dates(value.Index(i))...)
		}
	}
	return found
}

func TestMockMovesEveryDateWithTheBaseDate(t *testing.T) {
	written := load(t, NewMock(date(t, "2027-01-04"), time.Now))
	moved := load(t, NewMock(date(t, "2027-01-14"), time.Now))
	require.Equal(t, "2027-01-14", moved.BaseDate.String())

	before, after := dates(reflect.ValueOf(*written)), dates(reflect.ValueOf(*moved))
	require.Greater(t, len(before), 300)
	require.Len(t, after, len(before))
	for i := range before {
		require.Equal(t, before[i].AddDays(10), after[i])
	}
}

func TestMockIsRepeatableAndNotShared(t *testing.T) {
	mock := NewMock(date(t, "2027-01-04"), time.Now)
	first := load(t, mock)
	want := first.Stocks[0]
	first.Stocks[0].Qty++
	require.Equal(t, want, load(t, mock).Stocks[0])
}

func TestMockFollowsTheCalendarWithoutABaseDate(t *testing.T) {
	now := time.Date(2027, 3, 1, 15, 59, 0, 0, time.UTC) // 23:59 in China
	mock := NewMock(0, func() time.Time { return now })
	require.Equal(t, "2027-03-01", load(t, mock).BaseDate.String())
	now = now.Add(time.Minute)
	require.Equal(t, "2027-03-02", load(t, mock).BaseDate.String())
}
