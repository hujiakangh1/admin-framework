package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/service/shortage"
)

// MaxRows is the most rows of one kind that a tool returns.
const MaxRows = 30

const (
	ShortagesTool = "query_shortages"
	SupplyTool    = "query_material_supply"
	ChangesTool   = "query_engineering_changes"
	HistoryTool   = "query_material_history"
)

// Definitions is the only description of the tools. The page's chat and the
// MCP server both use it. All tools only read.
var Definitions = []Definition{
	{
		Name: ShortagesTool,
		Description: "查询缺料清单。返回汇总数字（summary：缺料订单数 orders、物料数 materials、最早影响日期 earliest；total：缺料条数；overdue：已逾期条数；" +
			"byOrder、byReason：每张订单、每种主要原因的条数），以及每条缺料的需求日期、缺料数量 short、原因 reasons（primary 为 true 的是主要原因）、" +
			"依据的单据 evidence 和处理建议 advice。没有缺料时 note 说明原因。都不填时查询全部未完工订单。",
		Schema: json.RawMessage(`{"type":"object","properties":{
			"days":{"type":"integer","description":"未来多少天，从基准日当天算起，并包含已逾期的需求。例如“未来两周”填 14。不能和 from、to 同时填"},
			"from":{"type":"string","description":"需求日期的开始日期，格式 2027-01-04"},
			"to":{"type":"string","description":"需求日期的结束日期，格式 2027-01-17"},
			"order":{"type":"string","description":"生产订单号，须写完整"},
			"material":{"type":"string","description":"物料或产品的编码或名称"}
		},"additionalProperties":false}`),
	},
	{
		Name: SupplyTool,
		Description: "查询一种物料的供应情况：可用、待检、冻结库存（usable、inspecting、frozen），采购未到货（onOrder）和采购订单，" +
			"计划未转采购（notConverted）和计划订单，以及哪些生产订单需要它、各分配了多少。",
		Schema: json.RawMessage(`{"type":"object","properties":{
			"material":{"type":"string","description":"物料编码或名称"}
		},"required":["material"],"additionalProperties":false}`),
	},
	{
		Name:        ChangesTool,
		Description: "查询工程变更：产品、涉及的物料、变更动作（added 新增、removed 取消、modified 修改）、生效日期、是否已审核、是否已生效（inForce）。至少填一个条件。",
		Schema: json.RawMessage(`{"type":"object","properties":{
			"number":{"type":"string","description":"变更单号，须写完整"},
			"product":{"type":"string","description":"产品编码或名称"},
			"material":{"type":"string","description":"物料编码或名称"}
		},"additionalProperties":false}`),
	},
	{
		Name:        HistoryTool,
		Description: "查询一种物料设定的提前期（leadDays）和最近的到货记录：每次实际天数 days、比设定多几天 over，以及提前期是否持续偏短的结论 conclusion。",
		Schema: json.RawMessage(`{"type":"object","properties":{
			"material":{"type":"string","description":"物料编码或名称"}
		},"required":["material"],"additionalProperties":false}`),
	},
}

// Titles are the names of the tools on the page.
var Titles = map[string]string{ShortagesTool: "查询缺料清单", SupplyTool: "查询物料供应情况", ChangesTool: "查询工程变更", HistoryTool: "查询物料参数和到货记录"}

type shortagesArguments struct {
	Days     int    `json:"days,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Order    string `json:"order,omitempty"`
	Material string `json:"material,omitempty"`
}

// paths are the interfaces that answer the same queries over HTTP.
var paths = map[string]string{ShortagesTool: "/shortage/list", SupplyTool: "/shortage/supply", ChangesTool: "/shortage/changes", HistoryTool: "/shortage/material"}

// Request turns the use of a tool into a request to the main server, with the
// same check of the arguments as Use.
func Request(name string, arguments json.RawMessage) (path string, query url.Values, err error) {
	query = url.Values{}
	set := func(key, value string) {
		if value != "" {
			query.Set(key, value)
		}
	}
	switch name {
	case ShortagesTool:
		var a shortagesArguments
		err = decode(arguments, &a)
		if a.Days != 0 {
			set("days", strconv.Itoa(a.Days))
		}
		set("from", a.From)
		set("to", a.To)
		set("order", a.Order)
		set("material", a.Material)
		set("pageSize", strconv.Itoa(MaxRows))
	case ChangesTool:
		var q shortage.ChangeQuery
		err = decode(arguments, &q)
		set("number", q.Number)
		set("product", q.Product)
		set("material", q.Material)
	case SupplyTool, HistoryTool:
		var q shortage.MaterialQuery
		err = decode(arguments, &q)
		set("material", q.Material)
	default:
		err = fmt.Errorf("没有这个工具：%.50s", name)
	}
	return paths[name], query, err
}

// Use runs one tool. Its errors are meant for the model and the page.
func Use(view *shortage.View, name string, arguments json.RawMessage) (any, error) {
	switch name {
	case ShortagesTool:
		var a shortagesArguments
		if err := decode(arguments, &a); err != nil {
			return nil, err
		}
		return result(view.List(shortage.ListQuery{Days: a.Days, From: a.From, To: a.To, Order: a.Order, Material: a.Material, PageSize: MaxRows}))
	case SupplyTool:
		var q shortage.MaterialQuery
		if err := decode(arguments, &q); err != nil {
			return nil, err
		}
		s, err := view.Supply(q)
		s.Stocks = firstRows(s.Stocks, &s.Truncated)
		s.Purchases = firstRows(s.Purchases, &s.Truncated)
		s.Plans = firstRows(s.Plans, &s.Truncated)
		s.Demands = firstRows(s.Demands, &s.Truncated)
		return result(s, err)
	case ChangesTool:
		var q shortage.ChangeQuery
		if err := decode(arguments, &q); err != nil {
			return nil, err
		}
		c, err := view.Changes(q)
		c.Changes = firstRows(c.Changes, &c.Truncated)
		return result(c, err)
	case HistoryTool:
		var q shortage.MaterialQuery
		if err := decode(arguments, &q); err != nil {
			return nil, err
		}
		return result(view.History(q))
	}
	return nil, fmt.Errorf("没有这个工具：%.50s", name)
}

func result[T any](value T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return value, nil
}

func firstRows[T any](rows []T, truncated *bool) []T {
	if len(rows) > MaxRows {
		*truncated = true
		return rows[:MaxRows]
	}
	return rows
}

// decode refuses unknown fields: a filter that is silently ignored would
// change what the answer means.
func decode(arguments json.RawMessage, into any) error {
	if len(bytes.TrimSpace(arguments)) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(arguments))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("参数格式不正确，请按工具说明填写")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("参数格式不正确，请按工具说明填写")
	}
	return nil
}

func rowsOf(value any) int {
	switch v := value.(type) {
	case shortage.List:
		return v.Total
	case shortage.Supply:
		return len(v.Stocks) + len(v.Purchases) + len(v.Plans)
	case shortage.Changes:
		return len(v.Changes)
	case shortage.History:
		return len(v.Receipts)
	}
	return 0
}
