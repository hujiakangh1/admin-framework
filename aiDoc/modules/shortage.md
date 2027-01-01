# 缺料分析 Agent

规则见 `docs/superpowers/specs/2026-12-31-shortage-agent-design.md`，启动和演示见 `docs/shortage-agent-demo.md`。

## 代码位置

- 数据结构：`server/model/shortage/`。`snapshot.go` 是两种来源共用的数据，`result.go` 是计算结果，`ask.go` 是提问记录表。
- 计算：`server/service/shortage/`。`engine.go` 分配供应，`reasons.go` 判断原因，`advice.go` 写建议，`view.go` 是页面、工具和 MCP 共用的查询。
- 数据来源：`service/shortage/source/`。模拟数据由 `cmd/shortage-mockgen` 生成，不要手工改 `mock-data.json`。
- Agent：`service/shortage/agent/`。`tools.go` 是工具定义，`check.go` 核对回答，`fallback.go` 是系统兜底的回答。
- 缓存、模型选择和提问记录：`service/shortage/analysis/`。
- MCP：`server/mcp/shortage.go`，带用户令牌调用主服务的接口。
- 接口和菜单清单：`service/shortage/provision.go`，由 `auto_upgrade_access.go` 的 `shortage-access` 登记给角色 888。
- 前端：`web/src/view/production/shortage/`；事件流读取用 `web/src/utils/eventStream.ts`。
- 评测：`server/cmd/shortage-eval`，完整报告写到 `private/`，摘要在 `docs/shortage-agent-eval.md`。

## 修改时要注意

- **先对全部订单分配供应，再筛选。** 先筛选会漏掉范围外订单占用的库存。
- **大模型不计算。** 它需要的合计、条数都要由工具给出；新增字段后，核对会自动认识里面的数字。
- **仓库是公开的，标准答案、完整评测报告和讲稿只放在本地 `private/`，不要提交。** 没有标准答案时比对测试会跳过，所以自动检查只能靠 `TestScenarioResultsHaveNotChanged` 的校验值发现结果变化；要更新它，先在有标准答案的电脑上让 `TestEngineMatchesTheAnswers` 通过。
- **业务代码不能引用标准答案**，有测试检查。改规则时先人工重新推算，不能照着程序结果改答案。
- 金蝶只能用 `kingdee` 包里的只读客户端，它在发出前拦下登录和查询以外的请求。
- 金蝶的单据和字段放在 `kingdee-fields`，仓库里只有留空的模板，不要猜。
- 密钥只读环境变量 `SHORTAGE_LLM_API_KEY`，不要加进 `config.Shortage`：系统配置页会显示和保存它。
- 提问和回答不写日志，`/shortage/ask` 不挂操作记录中间件。
- 核对发现不了“数字真实、用错了物料”，所以回答要一直附上计算出的明细。
- 改了提示词、工具或核对规则后，要重新运行评测。兜底的回答不算模型答对。
