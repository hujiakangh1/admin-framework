# 标准成本对比

规则见 `docs/superpowers/specs/2026-12-29-standard-cost-variance-design.md`。

## 代码位置

- 后端：`server/{model,service,api/v1,router}/standardcost/`。`service.go` 是查询、原因和完成，`excel.go` 是模板、检查、计算和导出。
- 接口和菜单清单：`service/standardcost/provision.go`，由 `initialize/auto_upgrade_access.go` 的 `cost-access` 登记给角色 888。
- 群提醒：`service/integration/notify/checks.go` 的 `costCheck`，只发待写数量。
- 前端：`web/src/view/cost/variance/`；下载 Excel 用 `web/src/utils/excelDownload.ts`。

## 修改时要注意

- **写操作都要经过 `Service.write`**，它锁住 `cost_settings` 第 1 行。
- 金额在库里是分（整数），接口里是元。价格差、费率差用“总差异 − 量差”得出，保证各项之和等于总差异，不要改成单独计算后舍入。
- `cost_months.pending` 是缓存，数据、原因或界限变化后都要调用 `count`。
- 原因记在“月份 + 产品编码 + 差异项目”上，并存下当时的金额；金额不同就算待写。重新上传会换掉产品行的 ID，原因不能关联 ID。
- 编码在 Go 里比较，不靠数据库：MySQL 默认不区分大小写。
- 读 Excel 用原始值（`RawCellValue`），否则会读到按格式舍入后的数。
- 上传失败的 `msg` 每行一处错误，页面用 `silentError` 自己显示。
- 半成品的差异会再次进入上层产品的“材料价格”，各产品的合计有重复，不能当作公司总差异。
- 模板用 `emptyWorkbook` 生成。不要用 excelize 重新打开流式写出的文件再保存，会产生重复属性，Excel 打不开。
- 改接口取数时，只需产生与 `parse` 相同的 `[]parsed`。
