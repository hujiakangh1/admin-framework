# Kingdee Cloud and Lingxing ERP Sales Order/Warehouse/Material Sync Design

## Summary

Build a backend integration module in the existing gin-vue-admin codebase to synchronize sales orders, warehouses, and material master data between Lingxing ERP and Kingdee Cloud Starry Sky/K3Cloud.

The first milestone implements a backend synchronization loop with simple management APIs. Frontend management pages are deferred. The synchronization directions are:

- Sales orders: Lingxing ERP -> Kingdee Cloud Starry Sky sales orders.
- Warehouses: Kingdee Cloud Starry Sky -> Lingxing ERP warehouses.
- Materials: Kingdee Cloud Starry Sky -> Lingxing ERP product/SKU master data.

## Goals

- Synchronize shipped/completed Lingxing sales orders into Kingdee as sales orders by updated-time incremental cursor.
- Synchronize enabled ordinary Kingdee warehouses into Lingxing.
- Synchronize enabled sellable ordinary Kingdee materials into Lingxing product/SKU master data.
- Store Kingdee and Lingxing connection credentials in database configuration tables, with sensitive fields encrypted at rest and masked in API responses.
- Support multiple connection configurations while allowing synchronization jobs to use one active default configuration at a time.
- Provide built-in standard field mappings plus database-configurable master-data mappings.
- Provide idempotency, sync state records, run logs, automatic retry, and manual rerun APIs.

## Non-goals for the first milestone

- Frontend configuration or log pages.
- Full configurable field-mapping designer.
- GVA plugin packaging.
- Refund, cancellation, split-order, multi-package, promotion discount, tax, freight, downstream receivable, or outbound-document workflows.
- Parallel synchronization of multiple active account-set/profile combinations.
- Full warehouse conflict strategy configuration.
- Service materials, virtual materials, bundle materials, variants, product images, rich-text product details, listing data, complex tax/category/customs attributes, and multi-unit conversion for materials.

## Existing project constraints

The implementation must follow the repository's current backend layering:

`Router -> API -> Service -> Model`

API handlers handle HTTP binding, validation, user context, and unified response output. Service code owns business orchestration and must not depend on `gin.Context`. External system connectors, mapping, synchronization, logs, and monitoring remain separate responsibilities.

The first milestone should be implemented as a normal backend module rather than a plugin. This reduces first-phase complexity while preserving a clean internal structure that can later be packaged as a GVA plugin if needed.

## Module boundary

Add a backend module named `integration`, with the business subdomain `kingdee_lingxing`.

Suggested structure:

```text
server/model/integration/
server/model/integration/request/
server/model/integration/response/
server/api/v1/integration/
server/router/integration/
server/service/integration/
server/service/integration/connectors/kingdee/
server/service/integration/connectors/lingxing/
server/service/integration/mapping/
server/service/integration/sync/
server/source/integration/
```

Responsibilities:

- `model/integration`: database models for connection configuration, master-data mappings, sync cursors, sync records, and run logs.
- `model/integration/request`: request DTOs for configuration, mapping, manual sync, retry, and log query APIs.
- `model/integration/response`: response DTOs that mask sensitive fields and expose consistent sync details.
- `api/v1/integration`: HTTP entrypoints only.
- `router/integration`: route registration with JWT and operation-record middleware.
- `service/integration`: configuration service, mapping service, sync orchestration, retry scheduling, and log queries.
- `connectors/kingdee`: Kingdee authentication/session handling, material query, warehouse query, sales-order lookup, and sales-order creation.
- `connectors/lingxing`: Lingxing authentication/signing, sales-order query, product/SKU create/update, and warehouse query/create/update.
- `source/integration`: optional future initialization for APIs, menus, and default dictionaries.

## Data model

### Connection configuration

Stores Kingdee and Lingxing API connection settings.

Key fields:

- `id`
- `name`
- `system_type`: `kingdee` or `lingxing`
- `base_url`
- `tenant_id`
- `account_id` / `acct_id`
- `app_key`
- `app_secret_encrypted`
- `username_encrypted`
- `password_encrypted`
- `extra_config_json`
- `is_active`
- `is_default`
- `remark`
- standard GVA timestamps and soft delete fields

Rules:

- Sensitive values are encrypted before persistence.
- Query responses return masked values only.
- For the first milestone, only one active default configuration per `system_type` is allowed.
- The table supports multiple saved configurations for later switching and future multi-profile support.

### Master-data mapping

Stores mappings for codes that differ between Lingxing and Kingdee.

Key fields:

- `id`
- `mapping_type`: `customer`, `material`, `warehouse`, `currency`, `organization`, or another supported type
- `source_system`
- `source_code`
- `source_name`
- `target_system`
- `target_code`
- `target_name`
- `profile_id` or configuration-group identifier
- `is_active`
- `remark`

Rules:

- Sales-order sync uses customer, material, warehouse, currency, and organization mappings.
- Warehouse sync updates warehouse mappings after successful create/update in Lingxing.
- Material sync updates material mappings after successful product/SKU create/update in Lingxing.
- Missing required mappings fail the record before calling the target system.

### Sync cursor

Stores incremental checkpoints.

Key fields:

- `id`
- `sync_type`: `sales_order_lingxing_to_kingdee`, `warehouse_kingdee_to_lingxing`, or `material_kingdee_to_lingxing`
- `profile_id` or configuration-group identifier
- `cursor_time`
- `cursor_token`
- `last_success_at`
- `last_error_at`

Rules:

- Sales-order sync reads Lingxing orders updated after `cursor_time`.
- Warehouse sync reads Kingdee warehouses updated after `cursor_time`.
- Material sync reads Kingdee materials updated after `cursor_time`.
- Cursor advancement must be conservative. It advances only after a batch is processed or after a safe checkpoint is reached, so records are not silently skipped.

### Sync record and idempotency

Stores one row per business object synchronization attempt and target result.

Key fields:

- `id`
- `sync_type`
- `source_system`
- `source_biz_no`
- `source_updated_at`
- `target_system`
- `target_biz_type`
- `target_biz_no`
- `target_biz_id`
- `idempotency_key`
- `status`: `pending`, `processing`, `success`, `failed`, `retrying`, `ignored`
- `retry_count`
- `next_retry_at`
- `last_error_code`
- `last_error_message`
- `last_payload_snapshot`
- `run_id`

Rules:

- `idempotency_key` has a unique index.
- Sales-order key format: `lingxing:sales_order:<order_no>->kingdee:sales_order`.
- Warehouse key format: `kingdee:warehouse:<warehouse_code>->lingxing:warehouse`.
- Material key format: `kingdee:material:<material_code>->lingxing:product_sku`.
- A successful record is skipped on later runs unless future requirements introduce update synchronization.
- A stale `processing` record can be retried after a timeout.

### Sync run log

Stores one row per manual, scheduled, or retry batch.

Key fields:

- `id`
- `run_id`
- `sync_type`
- `trigger_type`: `manual`, `scheduled`, `retry`
- `started_at`
- `finished_at`
- `status`: `running`, `success`, `partial_failed`, `failed`
- `total_count`
- `success_count`
- `failed_count`
- `skipped_count`
- `summary`

Rules:

- Every manual or scheduled run creates a run log.
- Counts are finalized even when some records fail.
- Runtime panics or fatal connector failures are recorded as failed runs.

## State machine

Single-record flow:

```text
pending -> processing -> success
```

Failure and retry flow:

```text
processing -> failed -> retrying -> processing -> success
```

Manual ignore flow:

```text
failed -> ignored
```

Rules:

- `mapping_missing` and `validation_failed` remain failed until mapping or source data is corrected.
- `network_error`, `rate_limited`, and retryable `remote_error` can be scheduled for automatic retry.
- Records that exceed the maximum retry count remain failed until manually rerun.

## Sales-order synchronization

### Scope

- Direction: Lingxing ERP -> Kingdee Cloud Starry Sky.
- Target document: Kingdee sales order.
- Source records: Lingxing sales orders with updated time after the cursor and status shipped/completed.

### Trigger modes

- Scheduled run.
- Manual run with optional time range.
- Retry run by record ID or run ID.

### Flow

1. Load the default active Lingxing configuration and the default active Kingdee configuration.
2. Read the `sales_order_lingxing_to_kingdee` cursor.
3. Query Lingxing sales orders updated after the cursor, using pagination until complete.
4. Filter to shipped/completed orders.
5. Generate the idempotency key from Lingxing order number and Kingdee sales-order target type.
6. Check the sync record table.
   - `success`: skip.
   - non-stale `processing`: skip or defer.
   - `failed` or `retrying`: process through retry flow.
   - missing record: create `pending`.
7. Mark the record `processing`.
8. Apply built-in field mapping and master-data mapping.
9. Validate required Kingdee fields.
10. Before creating, query Kingdee by external order number when supported.
11. If Kingdee already has the sales order, backfill target document details and mark `success`.
12. Otherwise, call Kingdee sales-order save/create.
13. On success, save target document number/ID and mark `success`.
14. On failure, save error details, calculate `next_retry_at`, and mark `failed`.
15. Advance the cursor to a safe processed updated time.
16. Finalize the run log.

### First-milestone fields

The initial sales-order payload covers:

- Document date.
- External order number.
- Customer.
- Sales organization.
- Settlement organization.
- Currency.
- Material code for each line.
- Quantity.
- Unit price or transaction amount.
- Warehouse.
- Platform/store/site source information.
- Remark.

Out of scope for this milestone:

- Refunds.
- Cancellations.
- Split orders.
- Multiple packages.
- Tax and freight accounting.
- Promotion and discount decomposition.
- Automatic downstream receivable or outbound documents.

### Sales-order failure handling

- Missing mapping: mark `failed` with `mapping_missing`; do not call Kingdee.
- Kingdee validation error: mark `failed` with `validation_failed`; wait for manual correction and rerun.
- Network or temporary remote errors: mark `failed`, set `next_retry_at`, and allow automatic retry.
- If Kingdee created a document but the local success update failed, a later rerun queries by external order number and backfills success instead of creating a duplicate.

## Material synchronization

### Scope

- Direction: Kingdee Cloud Starry Sky -> Lingxing ERP.
- Source records: enabled sellable ordinary Kingdee materials.
- Target behavior: create or update Lingxing product/SKU master data.

### Trigger modes

- Scheduled run.
- Manual run with optional time range or full refresh.
- Retry run by record ID or run ID.

### Flow

1. Load the default active Kingdee configuration and the default active Lingxing configuration.
2. Read the `material_kingdee_to_lingxing` cursor.
3. Query Kingdee materials updated after the cursor.
4. Filter to enabled, sellable, ordinary materials with material code, material name, and base unit.
5. Generate the idempotency key from Kingdee material code and Lingxing product/SKU target type.
6. Check or create the sync record.
7. Apply field mapping for base unit, category, brand, and optional product attributes when configured.
8. If category mapping is missing, use the configured default Lingxing category for the first milestone.
9. Validate required Lingxing product/SKU fields.
10. If Lingxing supports upsert, call upsert by external material code or SKU code.
11. If Lingxing does not support upsert, query by external code or SKU code; update if found, create if missing.
12. On success, save Lingxing product ID, SKU ID, or SKU code and mark `success`.
13. Upsert the material master-data mapping for later sales-order synchronization.
14. On failure, save error details, calculate `next_retry_at`, and mark `failed`.
15. Advance the cursor to a safe processed updated time.
16. Finalize the run log.

### First-milestone fields

The initial product/SKU payload covers:

- Material code as external code and SKU/MSKU candidate.
- Material name.
- Base unit.
- Material category or default Lingxing category.
- Specification/model.
- Barcode.
- Brand.
- Weight and volume when supported by Lingxing.
- Remark.

### Material failure handling

- Missing required code, name, or base unit: mark `failed` with `validation_failed`.
- Missing required organization/unit/category mapping: mark `failed` with `mapping_missing`, except category can use the first-milestone default category when configured.
- Lingxing returns already-exists: query the existing product/SKU, backfill mapping, and mark success when the business identity matches.
- Manual edits in Lingxing are overwritten for first-milestone basic fields because Kingdee is the material source of truth.
- If material synchronization succeeds but mapping persistence fails, mark the run partially failed and allow rerun to repair mapping.

## Warehouse synchronization

### Scope

- Direction: Kingdee Cloud Starry Sky -> Lingxing ERP.
- Source records: enabled ordinary Kingdee warehouses.
- Target behavior: create or update Lingxing warehouses.

### Trigger modes

- Scheduled run.
- Manual run with optional time range or full refresh.
- Retry run by record ID or run ID.

### Flow

1. Load the default active Kingdee configuration and the default active Lingxing configuration.
2. Read the `warehouse_kingdee_to_lingxing` cursor.
3. Query Kingdee warehouses updated after the cursor.
4. Filter to enabled ordinary warehouses.
5. Generate the idempotency key from Kingdee warehouse code and Lingxing warehouse target type.
6. Check or create the sync record.
7. Apply organization and warehouse field mappings.
8. Validate required Lingxing fields.
9. If Lingxing supports upsert, call upsert.
10. If Lingxing does not support upsert, query by external code or warehouse code; update if found, create if missing.
11. On success, save Lingxing warehouse ID/code and mark `success`.
12. Upsert the warehouse master-data mapping for later sales-order synchronization.
13. On failure, save error details, calculate `next_retry_at`, and mark `failed`.
14. Advance the cursor to a safe processed updated time.
15. Finalize the run log.

### First-milestone fields

The initial warehouse payload covers:

- Warehouse code.
- Warehouse name.
- Owning organization.
- Enabled status.
- Warehouse type.
- Address and remark when supported by Lingxing.

### Warehouse failure handling

- Missing organization mapping: mark `failed` with `mapping_missing` and do not create the target warehouse.
- Lingxing returns already-exists: query the existing target warehouse, backfill mapping, and mark success when the business identity matches.
- Manual edits in Lingxing are overwritten for first-milestone basic fields because Kingdee is the warehouse source of truth.
- If warehouse synchronization succeeds but mapping persistence fails, mark the run partially failed and allow rerun to repair mapping.

## Management APIs

Route prefix:

```text
/integration/kingdeeLingxing
```

Endpoints:

- `POST /config`: create connection configuration.
- `PUT /config`: update connection configuration.
- `GET /configList`: paginated configuration list with masked sensitive fields.
- `POST /config/setDefault`: set one active default configuration for a system type.
- `POST /config/testConnection`: test Kingdee or Lingxing connectivity.
- `POST /mapping`: create or update master-data mapping.
- `GET /mappingList`: paginated mapping list.
- `POST /sync/salesOrder/run`: manually trigger sales-order sync.
- `POST /sync/warehouse/run`: manually trigger warehouse sync.
- `POST /sync/material/run`: manually trigger material sync.
- `POST /sync/retry`: retry failed records by record ID or run ID.
- `GET /sync/logList`: paginated run logs.
- `GET /sync/recordList`: paginated sync records.
- `GET /sync/record`: sync record detail.

Response rules:

- Use the existing unified response shape: `{ code, data, msg }`.
- Use the existing pagination shape: `{ page, pageSize, total, list }`.
- Swagger comments must match the real behavior.

## Scheduled jobs

Use the existing `global.GVA_Timer` timer infrastructure.

Jobs:

- `KingdeeLingxingSalesOrderSync`: scheduled sales-order sync.
- `KingdeeLingxingWarehouseSync`: scheduled warehouse sync.
- `KingdeeLingxingMaterialSync`: scheduled material sync.
- `KingdeeLingxingRetrySync`: scheduled failed-record retry.

Default first-milestone intervals:

- Sales-order sync: every 10 minutes.
- Warehouse sync: every 30 minutes.
- Material sync: every 60 minutes.
- Retry sync: every 5 minutes.

Retry job rules:

- Select records with `status` in `failed` or `retrying`.
- Only retry records with `next_retry_at <= now`.
- Do not retry records that exceed the maximum retry count.
- Backoff intervals: 5 minutes, 15 minutes, 30 minutes, 1 hour, 2 hours.
- Default maximum retry count: 5.

The first milestone may hardcode default cron expressions while keeping fields in configuration tables for future online adjustment.

## Permissions, audit, and sensitive data

- All management APIs require JWT authentication.
- Mutating APIs use the existing operation-record middleware.
- Sensitive configuration fields are encrypted at rest.
- Sensitive fields are masked in API responses.
- Tokens, passwords, app secrets, and session cookies must not be written to sync logs.
- Payload snapshots store only desensitized summaries needed for troubleshooting.
- The schema reserves `tenant_id`, `profile_id`, or equivalent fields for future multi-tenant/multi-account-set isolation.

## Error categories

Use stable error codes so logs, retries, and future UI filters remain consistent:

- `auth_failed`: external system authentication failed; do not retry aggressively.
- `mapping_missing`: required master-data mapping is missing.
- `validation_failed`: target system business validation failed.
- `rate_limited`: external API throttled the request; retry later.
- `network_error`: transient network failure.
- `remote_error`: external system returned an unexpected or retryable error.
- `internal_error`: local validation, persistence, or unexpected service error.

## Testing plan

Unit and service-level tests should cover:

- Saving connection configuration encrypts sensitive values.
- Configuration list masks sensitive values.
- Only one active default configuration is allowed per system type.
- Required master-data mapping lookup succeeds and fails predictably.
- Sales-order idempotency key generation.
- Successfully synchronized sales orders are skipped on repeat runs.
- Existing Kingdee sales order by external order number is backfilled as success.
- Warehouse query-then-create or upsert logic.
- Warehouse sync writes warehouse master-data mapping after success.
- Material query-then-create or upsert logic.
- Material sync writes material master-data mapping after success.
- Cursor advancement does not skip failed records silently.
- Retry count and `next_retry_at` calculation.
- Manual retry by record ID or run ID.
- API request validation and unified response shape.

Connector tests should use interfaces and fake clients so test execution does not require real Kingdee or Lingxing credentials.

## Rollout and rollback

Rollout:

1. Deploy database migrations and backend code with scheduled jobs disabled or configured to no-op when no default configuration exists.
2. Create Kingdee and Lingxing configurations.
3. Test both connections.
4. Add required master-data mappings.
5. Run manual material synchronization.
6. Run manual warehouse synchronization.
7. Run manual sales-order synchronization for a small time range.
8. Enable scheduled jobs after logs show successful manual runs.

Rollback:

- Disable default configurations or scheduled jobs to stop outbound writes.
- Preserve sync records and logs for audit.
- Do not delete mapping or cursor tables during rollback.
- If external documents were created incorrectly, handle reversal in the owning external system according to customer business rules rather than deleting local logs.

## Technical debt intentionally deferred

- UI pages for configuration, mappings, logs, and retry operations.
- Runtime cron configuration page.
- Full field-mapping designer.
- Multiple active synchronization profiles.
- Plugin packaging.
- Advanced conflict policies for target-side manual edits.
- Observability dashboards and alert integrations.
