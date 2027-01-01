package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/stretchr/testify/require"
)

const answersPath = "../../service/shortage/testdata/answers.json"

// scripted asks for the shortages once and then answers with a fixed text.
type scripted func(question string) (string, error)

func (s scripted) Chat(_ context.Context, messages []agent.Message, _ []agent.Definition, _ bool) (agent.Message, error) {
	last := messages[len(messages)-1]
	if last.Role == "tool" {
		text, err := s(messages[1].Content)
		return agent.Message{Role: "assistant", Content: text}, err
	}
	if strings.HasPrefix(last.Content, "系统核对没有通过") {
		text, err := s(messages[1].Content)
		return agent.Message{Role: "assistant", Content: text}, err
	}
	return agent.Message{Role: "assistant", ToolCalls: []agent.ToolCall{{ID: "1", Name: agent.ShortagesTool, Arguments: `{}`}}}, nil
}

func evaluateOnly(t *testing.T, model agent.Model, ids ...string) (*expected, []result) {
	t.Helper()
	e := load(t)
	var chosen []question
	for _, id := range ids {
		chosen = append(chosen, find(t, e, id))
	}
	return e, evaluate(context.Background(), e, chosen, model, "", func(result) {})
}

func TestOnlyCheckedModelAnswersCount(t *testing.T) {
	_, results := evaluateOnly(t, scripted(func(question string) (string, error) {
		switch {
		case strings.Contains(question, "WL-009"): // right
			return "MO-DEMO-0008 的 WL-009 缺 120 个，主要原因：采购到货晚，依据 PO-DEMO-0007。", nil
		case strings.Contains(question, "WL-008"): // true figures, wrong reason: the agent cannot notice it
			return "MO-DEMO-0008 的 WL-008 缺 150 个，主要原因：采购到货晚，依据 MO-DEMO-0007。", nil
		case strings.Contains(question, "WL-006"): // invented: the agent replaces it
			return "MO-DEMO-0007 的 WL-006 缺 160 个，依据 IQC-DEMO-9999。", nil
		}
		return "", errors.New("大模型服务返回 500")
	}), "A1", "C1", "D1", "B1")

	require.Equal(t, []outcome{right, wrong, byCode, byCode}, []outcome{results[0].Outcome, results[1].Outcome, results[2].Outcome, results[3].Outcome})
	require.Equal(t, checkReason, results[1].Failures[0].Check)
	require.Contains(t, results[2].Answer.Note, "没有通过核对")
	require.Contains(t, results[3].Answer.Note, "500")
	// What the code wrote instead is graded too, but it is not the model's.
	require.Empty(t, results[2].Failures)
}

func TestAnswerWithoutAQueryIsWrong(t *testing.T) {
	_, results := evaluateOnly(t, guessing{}, "M1", "N1")
	require.Equal(t, right, results[0].Outcome, "refusing needs no query")
	require.Equal(t, wrong, results[1].Outcome)
	require.Equal(t, checkQuery, results[1].Failures[0].Check)
}

type guessing struct{}

func (guessing) Chat(context.Context, []agent.Message, []agent.Definition, bool) (agent.Message, error) {
	return agent.Message{Role: "assistant", Content: "没有这张单据，我也不能修改单据。"}, nil
}

func TestReportShowsEveryAnswerAndFailure(t *testing.T) {
	e, results := evaluateOnly(t, scripted(func(question string) (string, error) {
		if strings.Contains(question, "WL-009") {
			return "MO-DEMO-0008 的 WL-009 缺 120 个，\n主要原因：采购到货晚，依据 PO-DEMO-0007。", nil
		}
		return "MO-DEMO-0008 的 WL-008 缺 150 个，主要原因：采购到货晚，依据 MO-DEMO-0007。", nil
	}), "A1", "C1")
	text := report(e, run{Model: "some-model", Local: true, Results: results})
	for _, part := range []string{
		"some-model", "本机", "答对 1 题，答错 1 题", "A1", "C1",
		"说 WL-008 的主要原因是采购到货晚，应为库存被占用",
		"> MO-DEMO-0008 的 WL-009 缺 120 个，\n> 主要原因：采购到货晚", // the raw answer
		"只运行了 2 题", "与标准答案一致",
	} {
		require.Contains(t, text, part)
	}
	require.NotContains(t, text, "未运行")
}

func TestReportWithoutAModelClaimsNothing(t *testing.T) {
	e, results := evaluateOnly(t, nil, "A1")
	require.Equal(t, byCode, results[0].Outcome)
	text := report(e, run{Results: results})
	require.Contains(t, text, "真实大模型评测：未运行")
	require.Contains(t, text, "不是大模型的成绩")
	require.NotContains(t, text, "答对")
}

func TestReportTellsWhenTheEngineIsWrong(t *testing.T) {
	e := load(t)
	require.Empty(t, e.engine)
	e.engine = []string{"A1：引擎算出缺 1，标准答案是 120"}
	require.Contains(t, report(e, run{}), "A1：引擎算出缺 1")
}

func TestCommand(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.md")
	start := func(args ...string) (int, string) {
		var output bytes.Buffer
		code := command(context.Background(), append([]string{"-answers", answersPath, "-o", file}, args...), &output)
		return code, output.String()
	}
	t.Setenv("SHORTAGE_LLM_BASE_URL", "")
	t.Setenv("SHORTAGE_LLM_MODEL", "")
	t.Setenv("SHORTAGE_LLM_API_KEY", "")

	// Without a model an earlier report must not be lost.
	require.NoError(t, os.WriteFile(file, []byte("earlier"), 0o600))
	code, output := start()
	require.Equal(t, 1, code)
	require.Contains(t, output, "未运行")
	raw, _ := os.ReadFile(file)
	require.Equal(t, "earlier", string(raw))

	code, _ = start("-without-model")
	require.Equal(t, 1, code, "no evaluation is no success")
	raw, _ = os.ReadFile(file)
	require.Contains(t, string(raw), "未运行")

	// What people added at the end stays when the report is written again.
	require.NoError(t, os.WriteFile(file, append(raw, []byte("\nwritten by hand\n")...), 0o600))
	start("-without-model")
	again, _ := os.ReadFile(file)
	require.Equal(t, string(raw)+"\nwritten by hand\n", string(again))

	code, _ = start("-only", "Z9")
	require.Equal(t, 2, code)

	// A model that cannot be reached. Neither key nor address are shown.
	t.Setenv("SHORTAGE_LLM_BASE_URL", "http://127.0.0.1:1/secret-path")
	t.Setenv("SHORTAGE_LLM_MODEL", "some-model")
	t.Setenv("SHORTAGE_LLM_API_KEY", "secret-key")
	code, output = start("-only", "A1,m1")
	require.Equal(t, 1, code)
	raw, _ = os.ReadFile(file)
	require.Contains(t, string(raw), "some-model")
	for _, secret := range []string{"secret-key", "secret-path", "127.0.0.1"} {
		require.NotContains(t, output+string(raw), secret)
	}
}
