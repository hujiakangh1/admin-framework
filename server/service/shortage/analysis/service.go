// Package analysis serves the shortage analysis: it keeps the data that the
// queries read, chooses the language model and records the questions.
package analysis

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// KeyVariable names the only place that the model key is read from.
const KeyVariable = "SHORTAGE_LLM_API_KEY"

const (
	maxQuestion   = 500
	earlierTurns  = 3
	maxTurnAnswer = 1500
	saveTimeout   = 5 * time.Second
)

type Service struct {
	db     *gorm.DB
	config config.Shortage
	state  *state
	now    func() time.Time
	open   func(config.Shortage, *gorm.DB) (source.Source, error)
}

func NewService(db *gorm.DB, c config.Shortage) *Service {
	return &Service{db: db, config: c, state: shared, now: time.Now, open: source.Open}
}

// Origin tells where the data come from and how old they are.
type Origin struct {
	Source   string     `json:"source"`
	DataDate model.Date `json:"dataDate"`
	LoadedAt time.Time  `json:"loadedAt"`
}

func originOf(v *shortage.View) Origin {
	return Origin{Source: v.Source, DataDate: v.Snapshot.BaseDate, LoadedAt: v.LoadedAt}
}

// ModelInfo tells whether questions reach a language model.
type ModelInfo struct {
	Available bool   `json:"available"`
	Name      string `json:"name"`
	Problem   string `json:"problem"`
}

type ListView struct {
	shortage.List
	Origin
	Model ModelInfo `json:"model"`
}

func (s *Service) List(ctx context.Context, q shortage.ListQuery) (ListView, error) {
	view, err := s.view(ctx, false)
	if err != nil {
		return ListView{}, err
	}
	list, err := view.List(q)
	_, info := s.model()
	return ListView{List: list, Origin: originOf(view), Model: info}, err
}

func (s *Service) Detail(ctx context.Context, q shortage.DetailQuery) (model.Line, error) {
	return query(ctx, s, (*shortage.View).Detail, q)
}

func (s *Service) Supply(ctx context.Context, q shortage.MaterialQuery) (shortage.Supply, error) {
	return query(ctx, s, (*shortage.View).Supply, q)
}

func (s *Service) Changes(ctx context.Context, q shortage.ChangeQuery) (shortage.Changes, error) {
	return query(ctx, s, (*shortage.View).Changes, q)
}

func (s *Service) History(ctx context.Context, q shortage.MaterialQuery) (shortage.History, error) {
	return query(ctx, s, (*shortage.View).History, q)
}

func query[Q, R any](ctx context.Context, s *Service, ask func(*shortage.View, Q) (R, error), q Q) (found R, err error) {
	view, err := s.view(ctx, false)
	if err != nil {
		return found, err
	}
	return ask(view, q)
}

// Refresh reads the data again. The old data stay when that fails.
func (s *Service) Refresh(ctx context.Context) (Origin, error) {
	view, err := s.view(ctx, true)
	if err != nil {
		return Origin{}, err
	}
	return originOf(view), nil
}

// model returns the configured model, or why there is none.
func (s *Service) model() (agent.Model, ModelInfo) {
	c, info := s.config, ModelInfo{Name: s.config.LLMModel}
	if c.LLMBaseURL == "" || c.LLMModel == "" {
		info.Problem = "没有配置大模型"
		return nil, info
	}
	if sourceName(c) != "mock" && !c.LLMAllowRealData {
		info.Problem = "没有允许把金蝶数据发给大模型（shortage.llm-allow-real-data）"
		return nil, info
	}
	key := strings.TrimSpace(os.Getenv(KeyVariable))
	client, err := agent.NewClient(c.LLMBaseURL, c.LLMModel, key, nil)
	if err != nil {
		info.Problem = err.Error()
		return nil, info
	}
	if u, err := url.Parse(strings.TrimSpace(c.LLMBaseURL)); key == "" && (err != nil || u.Scheme == "https") {
		info.Problem = "没有配置大模型密钥（环境变量 " + KeyVariable + "）"
		return nil, info
	}
	info.Available = true
	return client, info
}

type Reply struct {
	agent.Answer
	ID           uint   `json:"id"`
	Conversation string `json:"conversation"`
}

// Ask answers a question and records it. An empty conversation starts one.
func (s *Service) Ask(ctx context.Context, user uint, conversation, question string, emit func(agent.Call)) (Reply, error) {
	question = strings.TrimSpace(question)
	switch {
	case user == 0:
		return Reply{}, shortage.Invalid("请先登录")
	case question == "":
		return Reply{}, shortage.Invalid("请写下问题")
	case utf8.RuneCountInString(question) > maxQuestion:
		return Reply{}, shortage.Invalid("问题最多 500 个字")
	}
	if conversation == "" {
		conversation = uuid.NewString()
	} else if uuid.Validate(conversation) != nil || len(conversation) != 36 {
		return Reply{}, shortage.Invalid("对话编号不正确")
	}
	if !s.state.begin(user) {
		return Reply{}, shortage.Invalid("上一个问题还没有回答完，请稍候")
	}
	defer s.state.end(user)
	started := s.now()
	view, err := s.view(ctx, false)
	if err != nil {
		return Reply{}, err
	}
	chosen, info := s.model()
	in := agent.Input{View: view, Model: chosen, ModelProblem: info.Problem, Question: question, MaxCalls: s.config.MaxToolCalls}
	if chosen != nil {
		in.History = s.earlier(ctx, user, conversation, view.Source)
	}
	reply := Reply{Answer: agent.Run(ctx, in, emit), Conversation: conversation}
	record := model.Ask{
		Conversation: conversation, UserID: user, Source: view.Source, Question: question, Answer: reply.Text,
		Status: string(reply.Status), Note: reply.Note, Calls: reply.Calls, Millis: s.now().Sub(started).Milliseconds(),
	}
	if chosen != nil {
		record.Model = info.Name
	}
	saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	if s.quiet(saving).Create(&record).Error != nil {
		reply.Note += "这次提问没有保存到记录。"
	} else {
		reply.ID = record.ID
	}
	return reply, nil
}

// quiet keeps questions and answers out of the SQL log.
func (s *Service) quiet(ctx context.Context) *gorm.DB {
	return s.db.Session(&gorm.Session{Context: ctx, Logger: logger.Discard})
}

// earlier are the last turns of the user's conversation. Those about another
// source are left out: Kingdee data must not reach a model by this way.
func (s *Service) earlier(ctx context.Context, user uint, conversation, from string) (turns []agent.Turn) {
	var rows []model.Ask
	err := s.quiet(ctx).Where("user_id = ? AND conversation = ? AND source = ? AND status <> ?", user, conversation, from, string(agent.Canceled)).
		Order("id DESC").Limit(earlierTurns).Find(&rows).Error
	if err != nil {
		return nil // the question can be answered without them
	}
	slices.Reverse(rows)
	for _, row := range rows {
		answer := []rune(row.Answer)
		turns = append(turns, agent.Turn{Question: row.Question, Answer: string(answer[:min(len(answer), maxTurnAnswer)])})
	}
	return turns
}

type AskQuery struct {
	Conversation string `form:"conversation"`
	Page         int    `form:"page"`
	PageSize     int    `form:"pageSize"`
}

type Asks struct {
	List  []model.Ask `json:"list"`
	Total int64       `json:"total"`
}

// Asks returns the user's own questions, the latest first.
func (s *Service) Asks(user uint, q AskQuery) (Asks, error) {
	found := Asks{List: []model.Ask{}}
	if user == 0 {
		return found, shortage.Invalid("请先登录")
	}
	size := min(max(q.PageSize, 0), 100)
	if size == 0 {
		size = 20
	}
	rows := s.quiet(context.Background()).Model(&model.Ask{}).Where("user_id = ?", user)
	if q.Conversation != "" {
		rows = rows.Where("conversation = ?", q.Conversation)
	}
	if err := rows.Count(&found.Total).Error; err != nil {
		return found, err
	}
	err := rows.Order("id DESC").Offset((min(max(q.Page, 1), 1_000_000) - 1) * size).Limit(size).Find(&found.List).Error
	return found, err
}
