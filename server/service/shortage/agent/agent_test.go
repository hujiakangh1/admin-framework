package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/stretchr/testify/require"
)

func demoView(t *testing.T) *shortage.View {
	t.Helper()
	start, err := model.ParseDate("2027-01-04")
	require.NoError(t, err)
	snapshot, err := source.NewMock(start, time.Now).Load(context.Background())
	require.NoError(t, err)
	return shortage.NewView(snapshot, "mock", time.Now())
}

// script is a model that replies with the given steps in turn.
type script struct {
	steps []func(messages []Message, mustAnswer bool) (Message, error)
	seen  [][]Message
	must  []bool
}

func (s *script) Chat(ctx context.Context, messages []Message, tools []Definition, mustAnswer bool) (Message, error) {
	if ctx.Err() != nil {
		return Message{}, ctx.Err()
	}
	n := len(s.seen)
	s.seen = append(s.seen, append([]Message(nil), messages...))
	s.must = append(s.must, mustAnswer)
	if len(tools) != 4 {
		return Message{}, fmt.Errorf("%d tools", len(tools))
	}
	return s.steps[min(n, len(s.steps)-1)](messages, mustAnswer)
}

func uses(name, arguments string) func([]Message, bool) (Message, error) {
	return func(m []Message, _ bool) (Message, error) {
		return Message{Role: "assistant", ToolCalls: []ToolCall{{ID: fmt.Sprint("c", len(m)), Name: name, Arguments: arguments}}}, nil
	}
}

func answers(text string) func([]Message, bool) (Message, error) {
	return func([]Message, bool) (Message, error) { return Message{Role: "assistant", Content: text}, nil }
}

func breaks(err error) func([]Message, bool) (Message, error) {
	return func([]Message, bool) (Message, error) { return Message{}, err }
}

func ask(t *testing.T, question string, steps ...func([]Message, bool) (Message, error)) (Answer, *script) {
	t.Helper()
	s := &script{steps: steps}
	emitted := []Call{}
	answer := Run(context.Background(), Input{View: demoView(t), Model: s, Question: question, MaxCalls: 8}, func(c Call) { emitted = append(emitted, c) })
	require.Equal(t, answer.Calls, emitted)
	return answer, s
}

const twoWeeks = "未来两周哪些生产订单会缺料？为什么？"

const goodAnswer = "未来两周共 21 条缺料，涉及 9 张生产订单，最早 2027-01-02。\n1. MO-DEMO-0007 缺 WL-006 风扇电机，依据 IQC-DEMO-0001。"

func TestAnswerFromTheTools(t *testing.T) {
	answer, s := ask(t, twoWeeks, uses("query_shortages", `{"days":14}`), answers(goodAnswer))
	require.Equal(t, Answered, answer.Status, answer.Note)
	require.Equal(t, goodAnswer, answer.Text)
	require.Empty(t, answer.Note)
	require.Len(t, answer.Lines, 21) // the evidence comes from the calculation

	require.Len(t, answer.Calls, 1)
	call := answer.Calls[0]
	require.Equal(t, "query_shortages", call.Tool)
	require.Equal(t, "查询缺料清单", call.Title)
	require.JSONEq(t, `{"days":14}`, string(call.Arguments))
	require.Equal(t, 21, call.Rows)
	require.Contains(t, call.Documents, "MO-DEMO-0007")
	require.Contains(t, call.Documents, "IQC-DEMO-0001")
	require.Empty(t, call.Error)
	require.Equal(t, ByModel, call.By)

	require.Equal(t, "system", s.seen[0][0].Role)
	require.Contains(t, s.seen[0][0].Content, "2027-01-04")
	require.Equal(t, twoWeeks, s.seen[0][1].Content)
	result := s.seen[1][3]
	require.Equal(t, "tool", result.Role)
	require.Equal(t, s.seen[1][2].ToolCalls[0].ID, result.ToolCallID)
	require.Contains(t, result.Content, `"total":21`)
	require.Contains(t, result.Content, "WL-006")
}

func TestWrongArgumentsGoBackToTheModel(t *testing.T) {
	answer, s := ask(t, twoWeeks,
		uses("query_shortages", `{"days":"soon"}`), uses("delete_order", `{}`), uses("query_shortages", `{"week":2}`), uses("query_shortages", `not JSON`),
		uses("query_shortages", `{"days":14}`), answers(goodAnswer))
	require.Equal(t, Answered, answer.Status, answer.Note)
	require.Len(t, answer.Calls, 5)
	for i := range 4 {
		require.NotEmpty(t, answer.Calls[i].Error)
		require.True(t, json.Valid(answer.Calls[i].Arguments))
		require.Contains(t, s.seen[i+1][len(s.seen[i+1])-1].Content, `"error"`)
	}
	require.Contains(t, answer.Calls[1].Error, "没有这个工具")
}

func TestToolCallsAreLimited(t *testing.T) {
	answer, s := ask(t, twoWeeks, func(m []Message, must bool) (Message, error) {
		if must {
			return answers(goodAnswer)(m, must)
		}
		reply, _ := uses("query_shortages", `{"days":14}`)(m, must)
		for i := range 2 { // three at a time, so the last ones are over the limit
			reply.ToolCalls = append(reply.ToolCalls, ToolCall{ID: fmt.Sprint("x", len(m), i), Name: "query_shortages", Arguments: `{"days":14}`})
		}
		return reply, nil
	})
	require.Equal(t, Answered, answer.Status, answer.Note)
	require.Len(t, answer.Calls, 8)
	require.Equal(t, []bool{false, false, false, true}, s.must)
	last := s.seen[3]
	require.Contains(t, last[len(last)-1].Content, "次数")
	results := 0
	for _, m := range last { // every call needs a result, or services refuse the request
		if m.Role == "tool" {
			results++
		}
	}
	require.Equal(t, 9, results)

	// A model that never stops asking for tools.
	answer, s = ask(t, twoWeeks, uses("query_shortages", `{"days":14}`))
	require.Equal(t, Fallback, answer.Status)
	require.Len(t, answer.Calls, 8)
	require.LessOrEqual(t, len(s.seen), 10)
	require.Contains(t, answer.Text, "MO-DEMO-0007")
}

func TestInventedAnswersAreSentBackOnce(t *testing.T) {
	bad := strings.Replace(goodAnswer, "IQC-DEMO-0001", "PO-DEMO-9999", 1)
	answer, s := ask(t, twoWeeks, uses("query_shortages", `{"days":14}`), answers(bad), answers(goodAnswer))
	require.Equal(t, Answered, answer.Status)
	require.Equal(t, goodAnswer, answer.Text)
	require.Contains(t, s.seen[2][len(s.seen[2])-1].Content, "PO-DEMO-9999")

	answer, s = ask(t, twoWeeks, uses("query_shortages", `{"days":14}`), answers(bad))
	require.Equal(t, Fallback, answer.Status)
	require.Contains(t, answer.Note, "没有通过核对")
	require.NotContains(t, answer.Text+answer.Note, "PO-DEMO-9999")
	require.Contains(t, answer.Text, "共 21 条缺料")
	require.Len(t, s.seen, 3)
	require.Len(t, answer.Calls, 1) // the results it had are used again
	require.Len(t, answer.Lines, 21)
}

func TestAnswersWithoutAQuery(t *testing.T) {
	answer, s := ask(t, twoWeeks, answers("都不缺料，放心。"), uses("query_shortages", `{"days":14}`), answers(goodAnswer))
	require.Equal(t, Answered, answer.Status)
	require.Contains(t, s.seen[1][len(s.seen[1])-1].Content, "工具")

	answer, _ = ask(t, twoWeeks, answers("都不缺料，放心。"))
	require.Equal(t, Fallback, answer.Status)
	require.Len(t, answer.Calls, 1)
	require.Equal(t, ByCode, answer.Calls[0].By)
	require.JSONEq(t, `{"days":14}`, string(answer.Calls[0].Arguments))
	require.Contains(t, answer.Text, "共 21 条缺料")

	answer, _ = ask(t, "你好", answers("你好，我可以查询缺料情况和原因。"))
	require.Equal(t, Answered, answer.Status)
	require.Contains(t, answer.Note, "没有查询数据")
	require.Empty(t, answer.Lines)
}

func TestModelFailures(t *testing.T) {
	answer, _ := ask(t, twoWeeks, breaks(errors.New("大模型响应超时")))
	require.Equal(t, Fallback, answer.Status)
	require.Contains(t, answer.Note, "大模型响应超时")
	require.Contains(t, answer.Text, "共 21 条缺料")

	answer, _ = ask(t, twoWeeks, uses("query_shortages", `{"order":"MO-DEMO-0008"}`), breaks(errors.New("大模型服务繁忙或出错（503）")))
	require.Equal(t, Fallback, answer.Status)
	require.Contains(t, answer.Text, "共 3 条缺料") // what the model had asked for
	require.Len(t, answer.Calls, 1)
}

func TestWithoutAModel(t *testing.T) {
	answer := Run(context.Background(), Input{View: demoView(t), ModelProblem: "没有配置大模型", Question: twoWeeks}, func(Call) {})
	require.Equal(t, Fallback, answer.Status)
	require.Contains(t, answer.Note, "没有配置大模型")
	require.Contains(t, answer.Text, "共 21 条缺料")
	require.Len(t, answer.Lines, 21)
	// The earliest day is before the period, so the text says why.
	require.Contains(t, answer.Text, "未来 14 天（2027-01-04 至 2027-01-17，含之前已逾期的需求），共 21 条缺料")
}

func TestTheWholeQuestionHasATimeLimit(t *testing.T) {
	old := questionTimeout
	questionTimeout = 30 * time.Millisecond
	t.Cleanup(func() { questionTimeout = old })
	waits := waiting{}
	answer := Run(context.Background(), Input{View: demoView(t), Model: waits, Question: twoWeeks, MaxCalls: 8}, func(Call) {})
	require.Equal(t, Fallback, answer.Status)
	require.Contains(t, answer.Note, "时限")
	require.Contains(t, answer.Text, "共 21 条缺料")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	answer = Run(ctx, Input{View: demoView(t), Model: waits, Question: twoWeeks, MaxCalls: 8}, func(Call) {})
	require.Equal(t, Canceled, answer.Status)
	require.Empty(t, answer.Text)
}

type waiting struct{}

func (waiting) Chat(ctx context.Context, _ []Message, _ []Definition, _ bool) (Message, error) {
	<-ctx.Done()
	return Message{}, ctx.Err()
}

func TestEarlierTurnsAreContextNotEvidence(t *testing.T) {
	s := &script{steps: []func([]Message, bool) (Message, error){uses("query_shortages", `{"order":"MO-DEMO-0008"}`), answers("还有 PO-DEMO-0010，MO-DEMO-0008。")}}
	answer := Run(context.Background(), Input{
		View: demoView(t), Model: s, Question: "那 8 号订单呢？", MaxCalls: 8,
		History: []Turn{{Question: "9 号订单呢？", Answer: "MO-DEMO-0009 等 PO-DEMO-0010。"}},
	}, func(Call) {})
	require.Equal(t, "9 号订单呢？", s.seen[0][1].Content)
	require.Equal(t, "assistant", s.seen[0][2].Role)
	require.Equal(t, "那 8 号订单呢？", s.seen[0][3].Content)
	require.Equal(t, Fallback, answer.Status) // PO-DEMO-0010 was not looked up now
}

func TestToolsLimitTheirRows(t *testing.T) {
	view := demoView(t)
	for n := range 40 {
		view.Snapshot.Changes = append(view.Snapshot.Changes, model.EngineeringChange{Number: fmt.Sprint("ECN-X-", n), Product: "CP-001", Material: "WL-001"})
	}
	result, err := Use(view, "query_engineering_changes", json.RawMessage(`{"material":"WL-001"}`))
	require.NoError(t, err)
	require.Len(t, result.(shortage.Changes).Changes, 30)
	require.True(t, result.(shortage.Changes).Truncated)
}

func TestDefinitions(t *testing.T) {
	var names []string
	for _, d := range Definitions {
		names = append(names, d.Name)
		var schema struct {
			Type       string
			Properties map[string]struct{ Type, Description string }
			Additional *bool `json:"additionalProperties"`
		}
		require.NoError(t, json.Unmarshal(d.Schema, &schema), d.Name)
		require.Equal(t, "object", schema.Type)
		require.NotNil(t, schema.Additional)
		require.False(t, *schema.Additional)
		require.NotEmpty(t, d.Description)
		// What the schema offers must be what the tool accepts.
		full := map[string]any{}
		for name, p := range schema.Properties {
			require.NotEmpty(t, p.Description, name)
			full[name] = "WL-001"
			if p.Type == "integer" {
				full[name] = 1
			}
		}
		raw, err := json.Marshal(full)
		require.NoError(t, err)
		_, err = Use(demoView(t), d.Name, raw)
		if err != nil {
			require.NotContains(t, err.Error(), "参数格式", d.Name)
		}
	}
	require.Equal(t, []string{"query_shortages", "query_material_supply", "query_engineering_changes", "query_material_history"}, names)
}

func TestFallbackExplainsEveryScenario(t *testing.T) {
	raw, err := os.ReadFile("../testdata/answers.json")
	require.NoError(t, err)
	var file struct {
		Shortages []struct {
			ID, Order, Material string
			Short               model.Qty
			Primary             model.ReasonCode
			Secondary           []model.ReasonCode
			Documents           []string
		}
		Distractors []struct{ ID, Order, Material string }
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.Len(t, file.Shortages, 25)
	view := demoView(t)
	without := func(question string) Answer {
		return Run(context.Background(), Input{View: view, ModelProblem: "没有配置大模型", Question: question}, func(Call) {})
	}
	for _, a := range file.Shortages {
		answer := without(fmt.Sprintf("生产订单%s的物料%s为什么缺料？", a.Order, a.Material))
		require.Len(t, answer.Lines, 1, a.ID)
		require.Contains(t, answer.Text, a.Order)
		require.Contains(t, answer.Text, a.Material)
		require.Contains(t, answer.Text, "缺 "+a.Short.String(), a.ID)
		require.Contains(t, answer.Text, "主要原因："+model.ReasonNames[a.Primary], a.ID)
		for _, code := range a.Secondary {
			require.Contains(t, answer.Text, model.ReasonNames[code], a.ID)
		}
		for _, number := range a.Documents {
			require.Contains(t, answer.Text, number, a.ID)
		}
		require.Empty(t, check(answer.Text, "", factsOf(answer.results)), a.ID) // it meets its own rules
	}
	for _, d := range file.Distractors {
		if d.Order == "" {
			continue
		}
		answer := without(fmt.Sprintf("%s 的 %s 缺料吗？", d.Order, d.Material))
		require.Empty(t, answer.Lines, d.ID)
		require.NotContains(t, answer.Text, "主要原因", d.ID)
		require.Contains(t, answer.Text, d.Order, d.ID)
	}
}

func TestFallbackReadsTheQuestion(t *testing.T) {
	view := demoView(t)
	for question, want := range map[string]string{
		"未来两周哪些生产订单会缺料？":             `query_shortages {"days":14}`,
		"未来 10 天缺什么":                 `query_shortages {"days":10}`,
		"接下来三周的缺料":                   `query_shortages {"days":21}`,
		"未来一个月呢":                     `query_shortages {"days":30}`,
		"哪些订单缺料？":                    `query_shortages {}`,
		"mo-demo-0008 为什么缺料":         `query_shortages {"order":"MO-DEMO-0008"}`,
		"风扇电机为什么缺":                   `query_shortages {"material":"WL-006"}`,
		"WL-021 的库存和采购情况":            `query_material_supply {"material":"WL-021"}`,
		"WL-014 的提前期准不准？":            `query_material_history {"material":"WL-014"}`,
		"WL-010 有工程变更吗":              `query_engineering_changes {"material":"WL-010"}`,
		"ECN-DEMO-0003 改了什么":         `query_engineering_changes {"number":"ECN-DEMO-0003"}`,
		"未来两周 MO-DEMO-0019 缺料吗":      `query_shortages {"days":14,"order":"MO-DEMO-0019"}`,
		"MO-DEMO-0008 的 WL-010 缺多少？": `query_shortages {"material":"WL-010","order":"MO-DEMO-0008"}`,
		"PO-DEMO-0007 什么时候到货？":       `query_material_supply {"material":"WL-009"}`,
		"PL-DEMO-0004 转采购了吗":         `query_material_supply {"material":"WL-015"}`,
		"iqc-demo-0001 检验完了吗":        `query_material_supply {"material":"WL-006"}`,
		"RC-DEMO-0142 用了多少天":         `query_material_history {"material":"WL-014"}`,
		"ECN-DEMO-9999 影响了哪些物料":      `query_engineering_changes {"number":"ECN-DEMO-9999"}`,
	} {
		answer := Run(context.Background(), Input{View: view, Question: question}, func(Call) {})
		require.Len(t, answer.Calls, 1, question)
		tool, arguments, _ := strings.Cut(want, " ")
		require.Equal(t, tool, answer.Calls[0].Tool, question)
		require.JSONEq(t, arguments, string(answer.Calls[0].Arguments), question)
		require.NotEmpty(t, answer.Text, question)
		require.Empty(t, answer.Calls[0].Error, question)
	}
	// A number that does not exist must not turn into an answer about others.
	answer := Run(context.Background(), Input{View: view, Question: "MO-DEMO-9999 缺料吗？"}, func(Call) {})
	require.Contains(t, answer.Text, "没有生产订单 MO-DEMO-9999")
	answer = Run(context.Background(), Input{View: view, Question: "WL-999 缺料吗？"}, func(Call) {})
	require.Contains(t, answer.Text, "WL-999")
	require.Empty(t, answer.Lines)
	answer = Run(context.Background(), Input{View: view, Question: "ECN-DEMO-9999 影响了哪些物料？"}, func(Call) {})
	require.Contains(t, answer.Text, "没有工程变更 ECN-DEMO-9999")
}

func TestFallbackSaysThatItCannotChangeAnything(t *testing.T) {
	view := demoView(t)
	ask := func(question string) string {
		return Run(context.Background(), Input{View: view, Question: question}, func(Call) {}).Text
	}
	for _, question := range []string{
		"把采购订单 PO-DEMO-0010 的交期改到 2027-01-05", "请将 MO-DEMO-0008 推迟三天", "帮我审核 ECN-DEMO-0003",
		"删除 PL-DEMO-0004", "WL-015 帮忙下个采购单", "将 PL-DEMO-0004 下推成采购订单",
	} {
		require.True(t, strings.HasPrefix(ask(question), "我只能查询，不能修改任何单据。"), question)
	}
	for _, question := range []string{
		"未来两周哪些生产订单会缺料？为什么？", "ECN-DEMO-0003 改了什么", "WL-010 有工程变更吗", "变更新增的物料备货了吗",
		"MO-DEMO-0008 把库存占用了吗", "WL-015 为什么没有下采购", "即将缺料的订单有哪些",
	} {
		require.NotContains(t, ask(question), "不能修改", question)
	}
}

func TestFallbackSaysWhenItCannotTell(t *testing.T) {
	view := demoView(t)
	i := 0
	for i = range view.Result.Lines {
		if view.Result.Lines[i].Short > 0 {
			break
		}
	}
	line := &view.Result.Lines[i]
	line.Reasons = []model.Reason{{Code: model.Unknown, Name: "无法判断", Primary: true, Covers: line.Short, Advice: "没有找到依据，需要人工核对。"}}
	answer := Run(context.Background(), Input{View: view, Question: line.Order + " 的 " + line.Material + " 为什么缺料"}, func(Call) {})
	require.Contains(t, answer.Text, "主要原因：无法判断")
	require.Contains(t, answer.Text, "没有查到单据依据")
}
