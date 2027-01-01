package shortage

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/stretchr/testify/require"
)

// answer is one hand-derived result. Only tests and the evaluation read it.
type answer struct {
	ID         string    `json:"id"`
	Order      string    `json:"order"`
	Material   string    `json:"material"`
	Short      model.Qty `json:"short"`
	Primary    string    `json:"primary"`
	Secondary  []string  `json:"secondary"`
	Documents  []string  `json:"documents"` // evidence, besides the order and its material list
	Derivation string    `json:"derivation"`
}

func readJSON(t *testing.T, path string, target any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(target))
}

// answersFile is kept out of the public repository. Without it only
// TestScenarioResultsHaveNotChanged guards the results.
const answersFile = "../../../private/shortage-answers.json"

func readAnswers(t *testing.T) (shortages, distractors []answer) {
	t.Helper()
	if _, err := os.Stat(answersFile); os.IsNotExist(err) {
		t.Skip("没有标准答案文件 private/shortage-answers.json")
	}
	var file struct {
		Shortages   []answer `json:"shortages"`
		Distractors []answer `json:"distractors"`
	}
	readJSON(t, answersFile, &file)
	return file.Shortages, file.Distractors
}

func TestAnswersCoverEveryReason(t *testing.T) {
	shortages, distractors := readAnswers(t)
	require.Len(t, shortages, 25)
	require.Len(t, distractors, 8)

	primary := map[string]int{}
	ids := map[string]bool{}
	for _, a := range shortages {
		primary[a.Primary]++
		ids[a.ID] = true
		require.Positive(t, a.Short, a.ID)
		require.NotEmpty(t, a.Derivation, a.ID)
		require.NotContains(t, a.Secondary, a.Primary, a.ID)
		require.Equal(t, a.Primary == "unknown", len(a.Documents) == 0, a.ID)
	}
	for _, a := range distractors {
		ids[a.ID] = true
		require.Zero(t, a.Short, a.ID)
		require.Empty(t, a.Primary, a.ID)
		require.NotEmpty(t, a.Derivation, a.ID)
	}
	require.Len(t, ids, 33)
	require.Equal(t, map[string]int{
		"purchase_late": 5, "not_purchased": 4, "stock_taken": 4, "stock_unavailable": 4,
		"engineering_change": 3, "lead_time": 2, "unknown": 3,
	}, primary)
}

func TestAnswersMatchTheMockData(t *testing.T) {
	var s model.Snapshot
	readJSON(t, "source/mock-data.json", &s)
	materials, numbers := map[string]bool{}, map[string]bool{}
	needDates := map[[2]string]model.Date{}
	for _, m := range s.Materials {
		materials[m.Code] = true
	}
	for _, o := range s.Orders {
		numbers[o.Number] = true
	}
	for _, r := range s.Requirements {
		needDates[[2]string{r.Order, r.Material}] = r.NeedDate
	}
	for _, k := range s.Stocks {
		numbers[k.Source] = true
	}
	for _, p := range s.Purchases {
		numbers[p.Number] = true
	}
	for _, p := range s.Plans {
		numbers[p.Number] = true
	}
	for _, c := range s.Changes {
		numbers[c.Number] = true
	}
	for _, r := range s.Receipts {
		numbers[r.Number] = true
	}

	shortages, distractors := readAnswers(t)
	for _, a := range append(append([]answer{}, shortages...), distractors...) {
		require.True(t, numbers[a.Order], a.ID)
		require.True(t, materials[a.Material], a.ID)
		for _, number := range a.Documents {
			require.True(t, number != "" && numbers[number], "%s %s", a.ID, number)
		}
	}

	var overdue, twoWeeks, later int
	for _, a := range shortages {
		need, ok := needDates[[2]string{a.Order, a.Material}]
		require.True(t, ok, a.ID)
		switch days := need - s.BaseDate; {
		case days < 0:
			overdue++
		case days < 14:
			twoWeeks++
		default:
			later++
		}
	}
	require.Equal(t, []int{1, 20, 4}, []int{overdue, twoWeeks, later})
}

// The program must not be able to look up the answers it is judged by.
func TestProgramDoesNotReadTheAnswers(t *testing.T) {
	files := 0
	for _, dir := range []string{"api", "config", "core", "global", "initialize", "mcp", "middleware", "model", "router", "service", "utils"} {
		require.NoError(t, filepath.WalkDir(filepath.Join("../..", dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files++
			raw, err := os.ReadFile(path)
			require.NotContains(t, string(raw), "shortage-answers", path)
			return err
		}))
	}
	require.Greater(t, files, 100)
}
