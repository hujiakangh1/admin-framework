package shortage

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/agent"
	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage/analysis"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ApiGroup struct{}

func service() *analysis.Service {
	return analysis.NewService(global.GVA_DB, global.GVA_CONFIG.Shortage)
}

const failed = "操作失败，请稍后重试"

// message returns what the user may see of an error and logs all others.
func message(c *gin.Context, err error) string {
	var refused shortage.Invalid
	if errors.As(err, &refused) {
		return refused.Error()
	}
	global.GVA_LOG.Error("缺料分析接口出错", zap.String("path", c.FullPath()), zap.Error(err))
	return failed
}

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		response.FailWithMessage(message(c, err), c)
		return
	}
	response.OkWithDetailed(data, "操作成功", c)
}

func bindQuery(c *gin.Context, into any) bool {
	if err := c.ShouldBindQuery(into); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return false
	}
	return true
}

// GetList
// @Tags      Shortage
// @Summary   获取缺料清单
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     days     query int    false "未来多少天，含当天和已逾期的需求；不能和起止日期同时填"
// @Param     from     query string false "需求日期从，如 2027-01-04"
// @Param     to       query string false "需求日期到"
// @Param     order    query string false "生产订单号"
// @Param     material query string false "物料或产品的编码或名称"
// @Param     reason   query string false "原因编码，如 purchase_late；不影响汇总数字"
// @Param     page     query int    false "页码"
// @Param     pageSize query int    false "每页条数，默认 50，最多 100"
// @Success   200   {object}  response.Response{data=analysis.ListView,msg=string} "汇总数字和缺料清单"
// @Router    /shortage/list [get]
func (a *ApiGroup) GetList(c *gin.Context) {
	var q shortage.ListQuery
	if bindQuery(c, &q) {
		data, err := service().List(c.Request.Context(), q)
		reply(c, data, err)
	}
}

// GetDetail
// @Tags      Shortage
// @Summary   获取一条缺料的分配过程和依据
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     order query string true "生产订单号"
// @Param     list  query string true "用料清单号"
// @Param     line  query int    true "用料清单行号"
// @Success   200   {object}  response.Response{data=shortage.Line,msg=string} "分配过程、原因和依据"
// @Router    /shortage/detail [get]
func (a *ApiGroup) GetDetail(c *gin.Context) {
	var q shortage.DetailQuery
	if bindQuery(c, &q) {
		data, err := service().Detail(c.Request.Context(), q)
		reply(c, data, err)
	}
}

// GetSupply
// @Tags      Shortage
// @Summary   获取物料的库存、采购和计划订单
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     material query string true "物料编码或名称"
// @Success   200   {object}  response.Response{data=shortage.Supply,msg=string} "物料的供应情况"
// @Router    /shortage/supply [get]
func (a *ApiGroup) GetSupply(c *gin.Context) {
	var q shortage.MaterialQuery
	if bindQuery(c, &q) {
		data, err := service().Supply(c.Request.Context(), q)
		reply(c, data, err)
	}
}

// GetChanges
// @Tags      Shortage
// @Summary   获取工程变更
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     number   query string false "变更单号，三个条件至少填一个"
// @Param     product  query string false "产品编码或名称"
// @Param     material query string false "物料编码或名称"
// @Success   200   {object}  response.Response{data=shortage.Changes,msg=string} "工程变更"
// @Router    /shortage/changes [get]
func (a *ApiGroup) GetChanges(c *gin.Context) {
	var q shortage.ChangeQuery
	if bindQuery(c, &q) {
		data, err := service().Changes(c.Request.Context(), q)
		reply(c, data, err)
	}
}

// GetMaterial
// @Tags      Shortage
// @Summary   获取物料参数和到货记录
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     material query string true "物料编码或名称"
// @Success   200   {object}  response.Response{data=shortage.History,msg=string} "提前期和最近的到货记录"
// @Router    /shortage/material [get]
func (a *ApiGroup) GetMaterial(c *gin.Context) {
	var q shortage.MaterialQuery
	if bindQuery(c, &q) {
		data, err := service().History(c.Request.Context(), q)
		reply(c, data, err)
	}
}

// GetAsks
// @Tags      Shortage
// @Summary   获取自己的提问记录
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     conversation query string false "对话编号"
// @Param     page         query int    false "页码"
// @Param     pageSize     query int    false "每页条数，默认 20，最多 100"
// @Success   200   {object}  response.Response{data=analysis.Asks,msg=string} "提问记录，最新的在前"
// @Router    /shortage/asks [get]
func (a *ApiGroup) GetAsks(c *gin.Context) {
	var q analysis.AskQuery
	if bindQuery(c, &q) {
		data, err := service().Asks(utils.GetUserID(c), q)
		reply(c, data, err)
	}
}

// Refresh
// @Tags      Shortage
// @Summary   重新读取缺料分析的数据
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=analysis.Origin,msg=string} "数据来源、基准日和读取时间"
// @Router    /shortage/refresh [post]
func (a *ApiGroup) Refresh(c *gin.Context) {
	data, err := service().Refresh(c.Request.Context())
	reply(c, data, err)
}

type askReq struct {
	Conversation string `json:"conversation"` // 对话编号，留空开始新对话
	Question     string `json:"question"`     // 问题，最多 500 字
}

// pingEvery is shorter than the usual minute after which proxies cut a silent
// connection.
const pingEvery = 15 * time.Second

// stream sends server-sent events. It starts with the first event, so that an
// earlier error can still be an ordinary reply.
type stream struct {
	c       *gin.Context
	mu      sync.Mutex
	started bool
}

func (s *stream) write(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		s.started = true
		header := s.c.Writer.Header()
		header.Set("Content-Type", "text/event-stream; charset=utf-8")
		header.Set("Cache-Control", "no-cache, no-transform")
		header.Set("X-Accel-Buffering", "no")
	}
	_, _ = s.c.Writer.WriteString(text) // a lost connection cancels the request
	s.c.Writer.Flush()
}

func (s *stream) send(event string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		event, raw = "error", []byte(`{"message":"`+failed+`"}`)
	}
	s.write(fmt.Sprintf("event: %s\ndata: %s\n\n", event, raw))
}

// keepAlive pings until the returned function is called.
func (s *stream) keepAlive() (stop func()) {
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		ticker := time.NewTicker(pingEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				s.write(": ping\n\n")
			}
		}
	}()
	return func() { close(done); <-ended }
}

// Ask
// @Tags      Shortage
// @Summary   提问缺料情况和原因
// @Description 返回事件流：每次工具调用一个 call 事件，最后一个 answer 事件；开始后出错时为 error 事件。开始前出错时返回普通的 JSON。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   text/event-stream
// @Param     data body askReq true "问题"
// @Success   200   {object}  analysis.Reply "answer 事件的内容"
// @Router    /shortage/ask [post]
func (a *ApiGroup) Ask(c *gin.Context) {
	var req askReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return
	}
	events := &stream{c: c}
	stop := events.keepAlive()
	answer, err := func() (analysis.Reply, error) {
		defer stop()
		return service().Ask(c.Request.Context(), utils.GetUserID(c), req.Conversation, req.Question, func(call agent.Call) { events.send("call", call) })
	}()
	switch {
	case err == nil:
		events.send("answer", answer)
	case events.started:
		events.send("error", gin.H{"message": message(c, err)})
	default:
		reply(c, nil, err)
	}
}
