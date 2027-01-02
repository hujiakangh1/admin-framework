package main

import (
	"os"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

func TestGenerateIsRepeatable(t *testing.T) {
	first, err := encode(generate())
	require.NoError(t, err)
	second, err := encode(generate())
	require.NoError(t, err)
	require.Equal(t, string(first), string(second))

	committed, err := os.ReadFile("../../" + outputFile)
	require.NoError(t, err)
	require.Equal(t, string(first), string(committed), "重新运行 go run ./cmd/shortage-mockgen")
}

func TestGeneratedData(t *testing.T) {
	s := generate()
	require.NoError(t, s.Validate())
	require.Equal(t, "2027-01-04", s.BaseDate.String())
	require.Len(t, s.Materials, 50)
	require.Len(t, s.Orders, 20)

	var numbers []string
	for _, o := range s.Orders {
		numbers = append(numbers, o.Number)
	}
	for _, r := range s.Requirements {
		numbers = append(numbers, r.Number)
	}
	for _, p := range s.Purchases {
		numbers = append(numbers, p.Number)
	}
	for _, p := range s.Plans {
		numbers = append(numbers, p.Number)
	}
	for _, c := range s.Changes {
		numbers = append(numbers, c.Number)
	}
	for _, r := range s.Receipts {
		numbers = append(numbers, r.Number, r.Purchase)
	}
	for _, k := range s.Stocks {
		if k.Status == shortage.Usable {
			require.Empty(t, k.Source)
		} else {
			numbers = append(numbers, k.Source)
		}
	}
	for _, number := range numbers {
		require.True(t, strings.Contains(number, "-DEMO-"), number)
	}
}

// A material list has to follow the BOM, or the data contradicts itself.
func TestMaterialListsFollowTheBOM(t *testing.T) {
	s := generate()
	type key struct{ order, material string }
	lines := map[key]shortage.Requirement{}
	for _, r := range s.Requirements {
		lines[key{r.Order, r.Material}] = r
	}
	expected := 0
	for _, o := range s.Orders {
		for _, b := range s.BOM {
			if b.Product != o.Product || o.Start < b.Effective {
				continue
			}
			expected++
			line, ok := lines[key{o.Number, b.Material}]
			require.True(t, ok, "%s %s", o.Number, b.Material)
			require.Equal(t, int64(o.Qty)/1_000_000*int64(b.Usage), int64(line.Required))
		}
	}
	require.Len(t, s.Requirements, expected)
}
