# 缺料分析：Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用户用中文提问，大模型调用 4 个只读工具查询计算结果并解释；回答先经代码核对；模型不可用时仍有清单、原因和代码生成的回答。

**Architecture:** `service/shortage`（纯计算）新增 `View`，提供 5 个查询。`service/shortage/agent` 放工具定义、大模型客户端、对话循环、回答核对和兜底回答，只依赖 `View`。`service/shortage/analysis` 负责取数缓存、配置和提问记录。HTTP 接口和现有 MCP 都用同一份工具定义。

**Tech Stack:** Go、Gin、GORM、mcp-go 0.41.1、OpenAI 兼容 `chat/completions`

**Spec:** `docs/superpowers/specs/2026-12-31-shortage-agent-design.md` 第 6、7 节

## Global Constraints

- 模型不计算：合计、按订单和按原因的条数都由工具给出。
- 限制：最多 8 次工具调用；单次模型请求 60 秒，单个工具 10 秒，整次 120 秒；问题最长 500 字；每个用户同时一个提问；工具每次最多返回 30 行。
- 密钥只读环境变量 `SHORTAGE_LLM_API_KEY`，不进入 `GVA_CONFIG`、响应、错误和日志。
- 提问、回答、单号不写日志；`/shortage/ask` 不挂操作记录中间件。
- 金蝶数据源下，`llm-allow-real-data` 不为 `true` 时不调用大模型。
- 菜单在第 5 步和页面一起登记，避免出现空白页。

## Review Focus

- 模型一直要求调用工具 → 用完次数后只能回答，不会无限循环（Task 3）。
- 模型没查数据就说“不缺料” → 不通过核对（Task 3）。
- 回答里出现 `PO-0007` 这样的缩写单号，或“1月6日”这样的日期 → 缩写不通过，真实日期通过（Task 3）。
- 用户中途关闭页面 → 停止请求模型，记录为“已取消”（Task 4）。
- 模型服务返回跳转或超大内容 → 不跟随、不读完，密钥不外泄（Task 2）。

## Task 1：查询

**Files:** Create `server/service/shortage/{view,view_test}.go`；Modify `server/model/shortage/result.go`

**Produces:** `NewView(s *Snapshot, source string, loadedAt time.Time) *View`；`List(ListQuery) (List, error)`、`Detail(DetailQuery) (Detail, error)`、`Supply(MaterialQuery) (Supply, error)`、`Changes(ChangeQuery) (Changes, error)`、`History(MaterialQuery) (History, error)`；`Invalid` 错误可直接显示

- [ ] 测试：两周 21 条、9 张订单；条数上限和截断；汇总不受原因筛选影响；查不到时说明原因（单号不存在、订单已结束、已领完、供应足够）；物料可用编码或名称，重名时列出候选；参数错误

## Task 2：大模型客户端

**Files:** Create `server/service/shortage/agent/{llm,llm_test}.go`；Modify `server/config/shortage.go`、`server/core/viper.go`、三个配置文件

**Produces:** `type Model interface { Chat(ctx context.Context, messages []Message, tools []Definition, mustAnswer bool) (Message, error) }`；`NewClient(baseURL, model, key string, client *http.Client) (*Client, error)`

- [ ] 测试：请求格式；工具调用和 `reasoning_content` 原样带回；429 和 5xx 重试一次，401 不重试；超时；截断的回答算失败；错误不含密钥和返回原文；不跟随跳转；非本机地址必须 https

## Task 3：工具、循环、核对、兜底

**Files:** Create `server/service/shortage/agent/{tools,agent,check,fallback}.go` 及测试

**Produces:** `Definitions []Definition`；`Call(view *shortage.View, name string, args json.RawMessage) (any, error)`；`Run(ctx, Input, emit func(Event)) Answer`

- [ ] 测试：正常、参数错误后改正、未知工具、次数用完、模型超时、编造单号、编造数字、重答通过、重答仍不通过、没有配置模型；25 个场景的兜底回答与标准答案一致

## Task 4：取数、记录、接口、权限、MCP

**Files:** Create `server/service/shortage/analysis/`、`server/service/shortage/provision.go`、`server/model/shortage/ask.go`、`server/api/v1/shortage/`、`server/router/shortage/`、`server/mcp/shortage.go` 及测试；Modify 各登记文件、`server/docs/`

- [ ] 测试：缓存、过期、换日、刷新失败；接口与权限清单一致；SSE 事件；只能看自己的记录；同时提问被拒；取消；日志和操作记录中没有问题和单号；MCP 工具与页面工具一致，经 HTTP 带 token
- [ ] 生成 Swagger；运行全部后端测试；用 SQLite 实际启动，经接口和 MCP 各走一遍；提交
