# Kingdee Lingxing Sync API Contract

## Response shape

All endpoints return the existing GVA response shape:

```json
{ "code": 0, "data": {}, "msg": "成功" }
```

Paginated endpoints return `data` using the existing GVA pagination shape:

```json
{ "page": 1, "pageSize": 10, "total": 0, "list": [] }
```

## Route prefix

`/integration/kingdeeLingxing`

## Endpoints

- `POST /config`: create connection configuration.
- `PUT /config`: update connection configuration.
- `GET /configList`: paginated configuration list with masked sensitive fields.
- `POST /config/setDefault`: set one active default configuration for one system type.
- `POST /config/testConnection`: authenticate the saved Kingdee or Lingxing configuration against its real endpoint. Check `data.ok`, not only the envelope code. A successful check does not assert business API permissions.
- `POST /mapping`: create or update master-data mapping.
- `GET /mappingList`: paginated mapping list.
- `POST /sync/salesOrder/run`, `POST /sync/warehouse/run`, `POST /sync/material/run`: run one sync synchronously with the active default Kingdee and Lingxing connections. Body `{ startTime?, endTime?, fullSync? }`: `startTime`/`endTime` are RFC3339 and only accepted for sales orders; `fullSync` (ignore cursor) only for warehouse and material.
- `POST /sync/retry`: body `{ recordId? , runId? }`. `recordId` retries one failed/retrying record; `runId` retries every failed/retrying record of that run; neither retries every due failed record. Records are made due now (retry count unchanged) and their sync types are rerun with trigger type `retry`. Response `data.runs` is a list of run results.
- `GET /sync/logList`: paginated run logs, filters `syncType`, `triggerType`, `status`, newest first.
- `GET /sync/recordList`: paginated sync records, filters `syncType`, `status`, `lastErrorCode`, `runId` (exact) and `sourceBizNo`, `targetBizNo` (case-insensitive contains), newest first.
- `GET /sync/record?id=`: one sync record; unknown id fails with `同步记录不存在`.
- `GET /sync/scheduleList`: `data = { list, intervals }`. `list` holds the four automatic plans in display order (`sales_order_lingxing_to_kingdee`, `warehouse_kingdee_to_lingxing`, `material_kingdee_to_lingxing`, `retry`) with `scheduleType, enabled, intervalMinutes, nextRunAt, lastRunAt, lastStatus, lastMessage, lastRunId, updatedBy`; `intervals` is `[5, 10, 30, 60, 1440]`.
- `PUT /sync/schedule`: body `{ scheduleType, enabled, intervalMinutes }`; returns the updated plan. Unknown type or interval fails with a message starting `自动同步参数错误`. Operation-recorded.

## Sync run response

`SyncRunResponse` = `{ runId, syncType, triggerType, status, totalCount, successCount, failedCount, skippedCount, summary }`.

- `code=0`, `msg=同步完成`: run status `success`.
- Non-zero `code` with `data`: the run happened but did not fully succeed (`partial_failed`/`failed`). `msg` explains why; per-record reasons (mapping missing, Kingdee/Lingxing business errors truncated to 200 characters) are in the sync records. `连接器未就绪：…` is reserved for a connector method that returns `transport.ErrNotImplemented`; none does today.
- Non-zero `code` without `data`: no run was started. Causes: invalid parameters (`同步参数错误：…`), no active default connection for one of the systems, a run of the same type already in progress in this process (`同类同步正在运行`), deployment key missing, or nothing to retry (`没有可重试的失败记录`).

Frontend request helpers already toast non-zero codes; pages render `data` when present.

## Cursor rule

A batch advances its cursor only when it had no failures and no record that was skipped because it is still failed/retrying or claimed by another run. Failed records therefore stay behind the cursor and are pulled again by the next run or retry.

## Interrupted records

A record still `processing` 10 minutes after it was claimed belongs to a process that died. The one-minute scheduler tick turns it into `failed` with `lastErrorCode` `interrupted`, one more retry and `nextRetryAt` now, so the next sync, the retry plan or a manual retry picks it up.

## Sensitive fields

The backend never returns raw `appSecret`, `username`, or `password`. Configuration responses contain masked display values only. Sensitive values are encrypted before persistence by the configuration service.

Runtime save/test operations require `INTEGRATION_SECRET_KEY` (16/24/32 bytes). There is no built-in key fallback. Listing uses `****` for populated encrypted credentials without decrypting them. AppKey remains masked. Empty fields or returned masks preserve existing credentials during edits; changing `systemType` requires a new record. Configuration save audit records omit request/response bodies.

Connection URLs must be absolute HTTP(S) URLs without userinfo, query or fragment. `extraConfigJson` accepts Kingdee `authMode` (`app`/`password`), `lcid`, `externalOrderNoField` (`^F[A-Za-z0-9_]{1,63}$`), `salesOrderBillType` (default `XSDD01_SYS`), `salerNumber`, `saleDeptNumber`, `taxRate` (0–100), `useOrgNumber`, `dailyCallLimit`, `beisenIdField` and `approvalNoField` (both with the pattern of `externalOrderNoField`); Lingxing accepts only `initialLookbackHours` (1–720, default 24); Beisen accepts `rootOrgId` (required, positive number) and `employTypes` (different numbers of 0 or more, default `[0,2]`); Feishu accepts none. Unknown or cross-system fields are rejected. Old unsafe URLs or unsupported options are not echoed by listing. Authentication requests time out after at most 30 seconds, honor cancellation and do not follow redirects. Detailed setup and old-ciphertext migration: `docs/integration-connections.md`.

## Configuration rules

- `systemType` is `kingdee`, `lingxing`, `beisen` or `feishu`. For Feishu, `appKey` is the App ID and `testConnection` proves only the App ID and App Secret, not the permissions of the app.
- The sync jobs of this contract use only Kingdee and Lingxing. Beisen connections are used by the `hr_*` hub flows and `cmd/hr-check`; nothing uses a Feishu connection yet.
- Multiple saved configurations are supported.
- Synchronization jobs use one active default configuration per system type in this milestone.

## Mapping rules

Mapping records connect source and target codes for master data such as:

- `customer`
- `material`
- `warehouse`
- `currency`
- `organization`
- `unit`
- `category`

Missing required mappings fail the relevant sync record before calling the target external API.

## Frontend status values

Sync record statuses:

- `pending`
- `processing`
- `success`
- `failed`
- `retrying`
- `ignored`

Run statuses:

- `running`
- `success`
- `partial_failed`
- `failed`

Automatic plan `lastStatus`:

- `success`
- `partial`
- `failed`
- `skipped_running`
- `skipped_not_configured`
- `nothing_to_retry`

## Frontend

- API client: `web/src/api/integration.ts`; types: `web/src/types/integration.ts`; code labels: `web/src/view/integration/labels.ts` (unknown codes are shown as-is).
- Pages: `view/integration/connections/index.vue` (连接配置), `view/integration/mappings/index.vue` (基础资料映射), `view/integration/sync/index.vue` (同步中心, with `AutoSyncPanel.vue` for automatic plans; enabling the sales order or retry plan asks for confirmation (retrying sales orders reruns the whole pull and can create new Kingdee orders), rules in `autoSync.ts`).
- Connection edits default to `preserveSecrets: true` when the record holds credentials; changing `baseUrl` forces re-entry of all saved credentials (`connectionForm.ts`).
- Routes are under JWT/Casbin. Fresh installs seed APIs, menus and authority 888 policies; existing deployments run `go run ./cmd/integration-provision --provision --authority=888 --apply` from `server/` and restart the API.
