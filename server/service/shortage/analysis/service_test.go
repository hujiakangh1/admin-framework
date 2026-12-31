package analysis

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/source"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const question = "未来两周哪些生产订单会缺料？为什么？"

var logged bytes.Buffer

func newDB(t *testing.T) *gorm.DB {
	t.Helper()
	logged.Reset()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.New(log.New(&logged, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.Ask{}))
	return db
}

func newService(t *testing.T, c config.Shortage) *Service {
	t.Helper()
	if c.Source != "kingdee" && c.BaseDate == "" {
		c.BaseDate = "2027-01-04"
	}
	return &Service{db: newDB(t), config: c, state: &state{}, now: time.Now, open: source.Open}
}

type counting struct {
	loads int
	err   error
}

func (c *counting) Load(ctx context.Context) (*model.Snapshot, error) {
	c.loads++
	if c.err != nil {
		return nil, c.err
	}
	day, _ := model.ParseDate("2027-01-04")
	return source.NewMock(day, time.Now).Load(ctx)
}

func withSource(t *testing.T, c config.Shortage) (*Service, *counting, *time.Time) {
	s, data, clock := newService(t, c), &counting{}, time.Date(2027, 1, 4, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	s.open = func(config.Shortage, *gorm.DB) (source.Source, error) { return data, nil }
	s.now = func() time.Time { return clock }
	return s, data, &clock
}

func TestDataIsReadOnceAndKingdeeAgainAfterTenMinutes(t *testing.T) {
	ctx := context.Background()
	s, data, clock := withSource(t, config.Shortage{Source: "kingdee"})
	for range 3 {
		_, err := s.List(ctx, shortage.ListQuery{})
		require.NoError(t, err)
	}
	require.Equal(t, 1, data.loads)
	*clock = clock.Add(11 * time.Minute)
	_, err := s.List(ctx, shortage.ListQuery{})
	require.NoError(t, err)
	require.Equal(t, 2, data.loads)

	s, data, clock = withSource(t, config.Shortage{Source: "mock"})
	_, err = s.List(ctx, shortage.ListQuery{})
	require.NoError(t, err)
	*clock = clock.Add(14 * time.Hour) // still the same day
	_, err = s.List(ctx, shortage.ListQuery{})
	require.NoError(t, err)
	require.Equal(t, 1, data.loads)
	*clock = clock.Add(2 * time.Hour) // the base date may be today
	_, err = s.List(ctx, shortage.ListQuery{})
	require.NoError(t, err)
	require.Equal(t, 2, data.loads)

	s.config.BaseDate = "2027-02-01" // changed settings count at once
	_, err = s.List(ctx, shortage.ListQuery{})
	require.NoError(t, err)
	require.Equal(t, 3, data.loads)
}

func TestRefresh(t *testing.T) {
	ctx := context.Background()
	s, data, _ := withSource(t, config.Shortage{Source: "kingdee"})
	_, err := s.Refresh(ctx)
	require.NoError(t, err)
	_, err = s.Refresh(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, data.loads)

	data.err = errors.New("读取采购订单失败：网络超时")
	_, err = s.Refresh(ctx)
	require.ErrorAs(t, err, new(shortage.Invalid))
	require.ErrorContains(t, err, "读取采购订单失败")
	_, err = s.List(ctx, shortage.ListQuery{}) // the last data stay usable
	require.NoError(t, err)
}

func TestListTellsWhereItIsFrom(t *testing.T) {
	s := newService(t, config.Shortage{})
	found, err := s.List(context.Background(), shortage.ListQuery{Days: 14})
	require.NoError(t, err)
	require.Equal(t, 21, found.Total)
	require.Equal(t, "mock", found.Source)
	require.False(t, found.LoadedAt.IsZero())
	require.False(t, found.Model.Available)
	require.Contains(t, found.Model.Problem, "没有配置大模型")
}

func TestWhichModelIsUsed(t *testing.T) {
	ready := config.Shortage{LLMBaseURL: "https://llm.example.test/v1", LLMModel: "demo-model"}
	for name, one := range map[string]struct {
		change  func(*config.Shortage)
		key     string
		problem string
	}{
		"ready":          {func(c *config.Shortage) {}, "k", ""},
		"no address":     {func(c *config.Shortage) { c.LLMBaseURL = "" }, "k", "没有配置大模型"},
		"no name":        {func(c *config.Shortage) { c.LLMModel = "" }, "k", "没有配置大模型"},
		"no key":         {func(c *config.Shortage) {}, "", "SHORTAGE_LLM_API_KEY"},
		"local, no key":  {func(c *config.Shortage) { c.LLMBaseURL = "http://127.0.0.1:9/v1" }, "", ""},
		"not encrypted":  {func(c *config.Shortage) { c.LLMBaseURL = "http://llm.example.test" }, "k", "https"},
		"real data":      {func(c *config.Shortage) { c.Source = "kingdee" }, "k", "没有允许"},
		"real, allowed":  {func(c *config.Shortage) { c.Source, c.LLMAllowRealData = "kingdee", true }, "k", ""},
		"real, no model": {func(c *config.Shortage) { c.Source, c.LLMModel = "kingdee", "" }, "k", "没有配置大模型"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(KeyVariable, one.key)
			c := ready
			one.change(&c)
			chosen, info := newService(t, c).model()
			require.Equal(t, one.problem == "", info.Available)
			require.Equal(t, one.problem == "", chosen != nil)
			require.Contains(t, info.Problem, one.problem)
			require.NotContains(t, info.Problem, "test-key")
		})
	}
}

func TestAskIsKept(t *testing.T) {
	s := newService(t, config.Shortage{})
	var calls []agent.Call
	reply, err := s.Ask(context.Background(), 7, "", " "+question+" ", func(c agent.Call) { calls = append(calls, c) })
	require.NoError(t, err)
	require.Equal(t, agent.Fallback, reply.Status)
	require.Len(t, calls, 1)
	require.NotZero(t, reply.ID)
	require.Len(t, reply.Conversation, 36)

	again, err := s.Ask(context.Background(), 7, reply.Conversation, "MO-DEMO-0008 为什么缺料？", func(agent.Call) {})
	require.NoError(t, err)
	require.Equal(t, reply.Conversation, again.Conversation)
	_, err = s.Ask(context.Background(), 8, "", "MO-DEMO-0009 为什么缺料？", func(agent.Call) {})
	require.NoError(t, err)

	mine, err := s.Asks(7, AskQuery{})
	require.NoError(t, err)
	require.EqualValues(t, 2, mine.Total)
	require.Equal(t, "MO-DEMO-0008 为什么缺料？", mine.List[0].Question) // latest first
	require.Equal(t, question, mine.List[1].Question)
	require.Equal(t, reply.Text, mine.List[1].Answer)
	require.Equal(t, "mock", mine.List[1].Source)
	require.Equal(t, 21, mine.List[1].Calls[0].Rows)
	require.JSONEq(t, `{"days":14}`, string(mine.List[1].Calls[0].Arguments))

	other, err := s.Asks(8, AskQuery{Conversation: reply.Conversation})
	require.NoError(t, err)
	require.Zero(t, other.Total)
	require.NotNil(t, other.List)

	for _, private := range []string{"未来两周", "MO-DEMO", "WL-0"} {
		require.NotContains(t, logged.String(), private)
	}
}

func TestQuestionsStayOutOfTheLogWhenTheTableIsMissing(t *testing.T) {
	s := newService(t, config.Shortage{})
	require.NoError(t, s.db.Migrator().DropTable(&model.Ask{}))
	logged.Reset()
	reply, err := s.Ask(context.Background(), 7, "", question, func(agent.Call) {})
	require.NoError(t, err) // the answer is worth more than its record
	require.Contains(t, reply.Text, "共 21 条缺料")
	require.Zero(t, reply.ID)
	require.Contains(t, reply.Note, "没有保存")
	require.NotContains(t, logged.String(), "MO-DEMO")
}

func TestAskRefuses(t *testing.T) {
	s := newService(t, config.Shortage{})
	for name, one := range map[string]struct {
		user                   uint
		conversation, question string
	}{
		"nobody": {0, "", question}, "empty": {7, "", "  "}, "too long": {7, "", strings.Repeat("长", 501)}, "conversation": {7, "x", question},
	} {
		_, err := s.Ask(context.Background(), one.user, one.conversation, one.question, func(agent.Call) {})
		require.ErrorAs(t, err, new(shortage.Invalid), name)
	}
}

// modelServer answers like an OpenAI-compatible service.
func modelServer(t *testing.T, reply func(w http.ResponseWriter, r *http.Request, body string)) config.Shortage {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		reply(w, r, string(raw))
	}))
	t.Cleanup(server.Close)
	return config.Shortage{LLMBaseURL: server.URL + "/v1", LLMModel: "demo-model"}
}

func TestOneQuestionAtATimeAndCanceling(t *testing.T) {
	asked := make(chan struct{}, 1)
	s := newService(t, modelServer(t, func(_ http.ResponseWriter, r *http.Request, _ string) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	ctx, leave := context.WithCancel(context.Background())
	done := make(chan Reply)
	go func() {
		reply, _ := s.Ask(ctx, 7, "", question, func(agent.Call) {})
		done <- reply
	}()
	<-asked
	_, err := s.Ask(context.Background(), 7, "", question, func(agent.Call) {})
	require.ErrorContains(t, err, "还没有回答完")
	leave()
	require.Equal(t, agent.Canceled, (<-done).Status)
	records, err := s.Asks(7, AskQuery{})
	require.NoError(t, err)
	require.Equal(t, "canceled", records.List[0].Status) // recorded although the user left
	require.Equal(t, "demo-model", records.List[0].Model)

	s.config = config.Shortage{BaseDate: "2027-01-04"}
	_, err = s.Ask(context.Background(), 7, "", question, func(agent.Call) {}) // free again
	require.NoError(t, err)
}

func TestEarlierTurns(t *testing.T) {
	var sent []string
	s := newService(t, modelServer(t, func(w http.ResponseWriter, _ *http.Request, body string) {
		sent = append(sent, body)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"我可以查询缺料情况。"}}]}`)
	}))
	first, err := s.Ask(context.Background(), 7, "", "第一问", func(agent.Call) {})
	require.NoError(t, err)
	for _, q := range []string{"第二问", "第三问", "第四问", "第五问"} {
		_, err = s.Ask(context.Background(), 7, first.Conversation, q, func(agent.Call) {})
		require.NoError(t, err)
	}
	last := sent[len(sent)-1]
	require.NotContains(t, last, "第一问") // the last three turns are enough
	require.Less(t, strings.Index(last, "第二问"), strings.Index(last, "第四问"))
	require.Less(t, strings.Index(last, "第四问"), strings.Index(last, "第五问"))

	_, err = s.Ask(context.Background(), 8, first.Conversation, "别人", func(agent.Call) {})
	require.NoError(t, err)
	require.NotContains(t, sent[len(sent)-1], "第五问") // not even with the conversation's number

	// What was said about real data must not reach a model through mock data.
	require.NoError(t, s.db.Model(&model.Ask{}).Where("user_id = ?", 7).Update("source", "kingdee").Error)
	_, err = s.Ask(context.Background(), 7, first.Conversation, "第六问", func(agent.Call) {})
	require.NoError(t, err)
	require.NotContains(t, sent[len(sent)-1], "第五问")
}
