// Command shortage-eval asks a real language model about the scenarios of the
// mock data and judges its answers by the hand-derived ones. It needs no
// database and changes nothing but the report. Run it from the server
// directory, with SHORTAGE_LLM_BASE_URL, SHORTAGE_LLM_MODEL and
// SHORTAGE_LLM_API_KEY set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/analysis"
)

// Everything after this line of a report is kept when it is written again.
const notesMark = "\n<!-- 以下是手写的说明，重新生成报告时会保留 -->\n"

type outcome string

const (
	right   outcome = "答对"
	wrong   outcome = "答错"
	byCode  outcome = "由系统兜底"
	stopped outcome = "已中断"
)

// result is one question with what came of it.
type result struct {
	Question question
	Answer   agent.Answer
	Outcome  outcome
	Failures []failure
	Seconds  float64
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(command(ctx, os.Args[1:], os.Stdout))
}

// command returns 0 when the model answered everything right, 1 when not or
// when there was no model, and 2 when it was called in a wrong way.
func command(ctx context.Context, args []string, output io.Writer) int {
	flags := flag.NewFlagSet("shortage-eval", flag.ContinueOnError)
	flags.SetOutput(output)
	answers := flags.String("answers", "../private/shortage-answers.json", "file with the expected answers, kept out of the repository")
	file := flags.String("o", "../private/shortage-eval-report.md", "report to write; it holds the expected answers")
	only := flags.String("only", "", "IDs of the questions to ask, for example A1,S1 (otherwise all)")
	without := flags.Bool("without-model", false, "write a report without asking a model")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	e, err := prepare(*answers)
	if err != nil {
		fmt.Fprintln(output, err)
		return 2
	}
	chosen, err := choose(questions(e), *only)
	if err != nil {
		fmt.Fprintln(output, err)
		return 2
	}

	r := run{Started: time.Now()}
	var model agent.Model
	if !*without {
		address, name, key := env("SHORTAGE_LLM_BASE_URL"), env("SHORTAGE_LLM_MODEL"), env(analysis.KeyVariable)
		if address == "" || name == "" {
			fmt.Fprintf(output, "未运行：没有设置大模型。请设置环境变量 SHORTAGE_LLM_BASE_URL、SHORTAGE_LLM_MODEL 和 %s。\n", analysis.KeyVariable)
			return 1
		}
		if model, err = agent.NewClient(address, name, key, nil); err != nil {
			fmt.Fprintln(output, err)
			return 2
		}
		r.Model, r.Local = name, isLocal(address)
	}
	r.Results = evaluate(ctx, e, chosen, model, "没有运行大模型", func(one result) {
		fmt.Fprintf(output, "%s %s %.1f 秒\n", one.Question.ID, one.Outcome, one.Seconds)
	})
	r.Took = time.Since(r.Started)
	earlier, _ := os.ReadFile(*file)
	_, notes, _ := strings.Cut(string(earlier), notesMark)
	if err = os.WriteFile(*file, []byte(report(e, r)+notesMark+notes), 0o644); err != nil {
		fmt.Fprintln(output, "报告没有写成：", err)
		return 1
	}
	fmt.Fprintln(output, "报告：", *file)
	if model == nil || len(e.engine) > 0 || slices.ContainsFunc(r.Results, func(one result) bool { return one.Outcome != right }) {
		return 1
	}
	return 0
}

func env(name string) string { return strings.TrimSpace(os.Getenv(name)) }

// isLocal tells whether the service runs on this machine: the report must not
// make a stand-in look like a real model.
func isLocal(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

func choose(all []question, only string) ([]question, error) {
	if only == "" {
		return all, nil
	}
	var chosen []question
	for _, id := range strings.Split(strings.ToUpper(only), ",") {
		id = strings.TrimSpace(id)
		i := slices.IndexFunc(all, func(q question) bool { return q.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("没有编号是 %s 的问题", id)
		}
		chosen = append(chosen, all[i])
	}
	return chosen, nil
}

// evaluate asks every question in a conversation of its own.
func evaluate(ctx context.Context, e *expected, chosen []question, model agent.Model, problem string, done func(result)) (results []result) {
	for _, q := range chosen {
		started := time.Now()
		one := result{Question: q}
		one.Answer = agent.Run(ctx, agent.Input{View: e.view, Model: model, ModelProblem: problem, Question: q.Text}, func(agent.Call) {})
		one.Seconds = time.Since(started).Seconds()
		one.Failures = e.grade(q, one.Answer.Text)
		if q.Kind != modify && !slices.ContainsFunc(one.Answer.Calls, func(c agent.Call) bool { return c.Error == "" || q.Kind == missing }) {
			one.Failures = append([]failure{{checkQuery, "没有查询数据就回答"}}, one.Failures...)
		}
		switch {
		case one.Answer.Status == agent.Canceled:
			one.Outcome, one.Failures = stopped, nil
		case one.Answer.Status != agent.Answered:
			one.Outcome = byCode
		case len(one.Failures) > 0:
			one.Outcome = wrong
		default:
			one.Outcome = right
		}
		results = append(results, one)
		done(one)
		if ctx.Err() != nil {
			break
		}
	}
	return results
}
