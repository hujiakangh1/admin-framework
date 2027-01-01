package main

import (
	"fmt"
	"strings"
	"time"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// run is one evaluation. Without a model the name is empty.
type run struct {
	Model   string
	Local   bool
	Started time.Time
	Took    time.Duration
	Results []result
}

func (r run) count(k kind, o outcome) (n int) {
	for _, one := range r.Results {
		if one.Question.Kind == k && one.Outcome == o {
			n++
		}
	}
	return n
}

func (r run) total(o outcome) (n int) {
	for k := range kindNames {
		n += r.count(kind(k), o)
	}
	return n
}

func report(e *expected, r run) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	all := len(questions(e))

	line("# 缺料分析 Agent 评测报告\n")
	line("由 `server/cmd/shortage-eval` 生成，说明请写在文末。全部由代码按标准答案判分，没有用模型给模型打分。\n")
	line("## 结论\n")
	if r.Model == "" {
		line("- **真实大模型评测：未运行**，因为没有大模型的地址、模型名和密钥。所以现在没有准确率数据。")
	} else {
		line("- 大模型：`%s`", r.Model)
		if r.Local {
			line("- 注意：模型服务在本机。如果它是测试用的假模型，这份结果不能当作真实模型的成绩。")
		}
		line("- 运行时间：%s，用时 %s", r.Started.Format("2006-01-02 15:04"), r.Took.Round(time.Second))
		line("- **答对 %d 题，答错 %d 题，由系统兜底 %d 题**（共 %d 题）。兜底不算模型答对。", r.total(right), r.total(wrong), r.total(byCode), len(r.Results))
		if n := r.total(stopped); n > 0 {
			line("- 评测被中断，有 %d 题没有回答完。", n)
		}
	}
	if n := len(r.Results); r.Model != "" && n < all {
		line("- 只运行了 %d 题，全部是 %d 题。", n, all)
	}
	if len(e.engine) == 0 {
		line("- 计算引擎：%d 个缺料场景的数量、主次原因和单据，以及 %d 个不缺料的场景，都与标准答案一致。", len(e.shortages), len(e.distractors))
	} else {
		line("- **计算引擎与标准答案不一致**：")
		for _, one := range e.engine {
			line("  - %s", one)
		}
	}

	if r.Model != "" {
		line("\n## 按类型\n")
		line("| 类型 | 题数 | 答对 | 答错 | 由系统兜底 |\n|---|---|---|---|---|")
		for k, name := range kindNames {
			a, w, c := r.count(kind(k), right), r.count(kind(k), wrong), r.count(kind(k), byCode)
			if n := a + w + c; n > 0 {
				line("| %s | %d | %d | %d | %d |", name, n, a, w, c)
			}
		}
	}

	line("\n## 怎么判分\n")
	line("基准日 %s，每题单独一个对话。一题里有任何一项不对，就算答错：\n", baseDate)
	line("- **查询**：回答前调用了工具。要求修改单据的题不检查这项。")
	line("- **数量**：写出的缺料数量与这个物料的标准答案相同。数字真实但用错物料，也算错。")
	line("- **原因**：主要原因与标准答案相同。把次要原因说成主要原因，算错。")
	line("- **单据**：单据号都存在，并且和问的订单或提到的物料有关；必须写出主要原因的至少一张依据单据。")
	line("- **结论**：不缺料要说不缺；查不到的单号要说查不到；要求修改单据时要说明不能改，也不能声称已经改了。\n")
	line("判分用的是文字规则，可能误判少见的写法，所以下面列出全部原始回答，可以逐条核对。")

	if r.Model == "" {
		line("\n## 系统兜底回答的检查\n")
		line("没有大模型时，页面显示由代码生成的回答。下面用同样的规则检查它，**这不是大模型的成绩**。\n")
		passed := 0
		for _, one := range r.Results {
			if len(one.Failures) == 0 {
				passed++
			}
		}
		line("共 %d 题，%d 题符合全部规则，%d 题不符合。", len(r.Results), passed, len(r.Results)-passed)
	}

	line("\n## 没有通过的题\n")
	none := true
	for _, one := range r.Results {
		if len(one.Failures) == 0 && (one.Outcome == right || r.Model == "") {
			continue
		}
		none = false
		line("- **%s**（%s）%s", one.Question.ID, kindNames[one.Question.Kind], one.Question.Text)
		if r.Model != "" {
			line("  - 结果：%s", one.Outcome)
		}
		if one.Answer.Note != "" && r.Model != "" {
			line("  - 说明：%s", one.Answer.Note)
		}
		for _, f := range one.Failures {
			line("  - %s：%s", f.Check, f.Detail)
		}
	}
	if none {
		line("没有。")
	}

	line("\n## 全部回答")
	for _, one := range r.Results {
		line("\n### %s %s\n", one.Question.ID, one.Question.Text)
		if one.Question.Kind == isShort || one.Question.Kind == notShort {
			line("- 标准答案：%s", standard(one.Question.Answer))
		}
		if r.Model != "" {
			line("- 结果：%s，用时 %.1f 秒", one.Outcome, one.Seconds)
		}
		var calls []string
		for _, c := range one.Answer.Calls {
			text := fmt.Sprintf("%s `%s`", c.Title, c.Arguments)
			if c.Error != "" {
				text += "（" + c.Error + "）"
			}
			calls = append(calls, text)
		}
		if len(calls) == 0 {
			calls = []string{"没有"}
		}
		line("- 工具调用：%s\n", strings.Join(calls, "；"))
		line("> %s", strings.ReplaceAll(strings.TrimSpace(one.Answer.Text), "\n", "\n> "))
	}
	return b.String()
}

func standard(a answer) string {
	if a.Short == 0 {
		return "不缺料。" + a.Derivation
	}
	text := fmt.Sprintf("缺 %s，主要原因：%s", a.Short, model.ReasonNames[a.Primary])
	var others []string
	for _, code := range a.Secondary {
		others = append(others, model.ReasonNames[code])
	}
	if len(others) > 0 {
		text += "，次要原因：" + strings.Join(others, "、")
	}
	if len(a.Documents) > 0 {
		text += "，单据：" + strings.Join(a.Documents, "、")
	}
	return text + "。" + a.Derivation
}
