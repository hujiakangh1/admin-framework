package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/stretchr/testify/require"
)

// named are the scenarios that the tests ask about.
var named = map[string]string{"WL-009": "A1", "WL-021": "A3", "WL-015": "B1", "WL-008": "C1", "WL-006": "D1", "WL-029": "G1"}

// standIn writes an answers file from the engine's own results. The real one
// is not in the repository, and grading can be tested without it: these tests
// are about the grading, not about the engine.
func standIn(t *testing.T) string {
	t.Helper()
	base, err := model.ParseDate(baseDate)
	require.NoError(t, err)
	snapshot, err := source.NewMock(base, time.Now).Load(context.Background())
	require.NoError(t, err)
	file := map[string][]answer{}
	for _, line := range shortage.Calculate(snapshot).Lines {
		a := answer{ID: named[line.Material], Order: line.Order, Material: line.Material, Short: line.Short}
		if line.Short == 0 {
			if a.ID = "X" + line.Order + line.Material; line.Material == "WL-012" {
				a.ID = "X1"
			} else if len(file["distractors"]) >= 7 {
				continue
			}
			file["distractors"] = append(file["distractors"], a)
			continue
		}
		if a.ID == "" {
			a.ID = "S" + line.Material
		}
		for i, reason := range line.Reasons {
			if i == 0 {
				a.Primary = reason.Code
			} else {
				a.Secondary = append(a.Secondary, reason.Code)
			}
			for _, one := range reason.Evidence {
				a.Documents = append(a.Documents, one.Number)
			}
		}
		file["shortages"] = append(file["shortages"], a)
	}
	raw, err := json.Marshal(file)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "answers.json")
	require.NoError(t, os.WriteFile(path, raw, 0o600))
	return path
}

func TestRealAnswers(t *testing.T) {
	const path = "../../../private/shortage-answers.json"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("没有标准答案文件 private/shortage-answers.json")
	}
	e, err := prepare(path)
	require.NoError(t, err)
	require.Empty(t, e.engine)
	require.Len(t, questions(e), 37)
	results := evaluate(context.Background(), e, questions(e), nil, "", func(result) {})
	for _, one := range results {
		require.Empty(t, one.Failures, one.Question.ID)
	}
}
