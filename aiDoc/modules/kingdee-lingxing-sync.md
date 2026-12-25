# Kingdee Lingxing Sync Module

## Scope

The `integration` backend module synchronizes sales orders, warehouses, and material master data between Lingxing ERP and Kingdee Cloud Starry Sky/K3Cloud.

First milestone directions:

- Sales orders: Lingxing ERP -> Kingdee Cloud Starry Sky sales orders.
- Warehouses: Kingdee Cloud Starry Sky -> Lingxing ERP warehouses.
- Materials: Kingdee Cloud Starry Sky -> Lingxing ERP product/SKU master data.

## Backend boundary

The module follows `Router -> API -> Service -> Model`.

- Router files register `/integration/kingdeeLingxing` routes.
- API files bind HTTP requests and return GVA unified responses.
- Service files orchestrate configuration, mapping, connector calls, sync state, retry, cursor, and logs.
- Model files define persistent tables for configuration, mappings, cursors, sync records, and run logs.
- Connector files isolate external API details for Kingdee and Lingxing.

## First milestone behavior

Connection configuration is now wired to real authentication: Kingdee application/password login and Lingxing token acquisition. The deployment supplies `INTEGRATION_SECRET_KEY`; stored secrets are decrypted only for authentication and never included in authentication errors or configuration operation-record bodies. See `docs/integration-connections.md` for configuration and migration.

Manual sync, retry, run-log and record queries are wired (`kingdee_lingxing_runtime.go`, `kingdee_lingxing_retry.go`, `kingdee_lingxing_query.go`). The runtime loads the active default configuration of each system, decrypts credentials and builds HTTP connectors; one run per sync type is allowed per process. Connector business methods are implemented (design: `docs/superpowers/specs/2026-12-15-kingdee-lingxing-connector-calls-design.md`) and tested against local fake servers only; real-account verification is pending:

- `connectors/transport`: `Do` (query, cookies, size cap, operation-named errors), `Login`, `Truncate`, `ParseChinaTime`; `ParseOptions` reads per-system business options.
- `connectors/lingxing`: request signing (`sign.go`), token session with one refresh (`session.go`), shipped Amazon orders with detail prices (`orders.go`), warehouse name matching and product upsert (`masterdata.go`). Store name is the source code for customer, organization and warehouse mappings.
- `connectors/kingdee`: login session with one re-login (`session.go`), paged `ExecuteBillQuery` (`query.go`: 1000 rows per page, advances by the rows received and stops only at an empty page, because the server may return short pages), warehouses/materials (`masterdata.go`), sales order lookup by the configured `externalOrderNoField` and save-only creation (`sales_order.go`).
- `connectors/transport/errors.go`: errors from shared HTTP calls and the Kingdee connector have a class. Lingxing's own errors have none, and its product save is not marked `Write` yet, so do not decide Lingxing retries by class. `transient`: try again later; `unknown`: a write was sent but its outcome is unclear, look the document up first; `rejected`: refused, do not repeat unchanged; `connection`: address, login or authorization is broken. Use `ClassOf` / `CodeOf`; error texts are unaffected.
- `connectors/kingdee/document.go`, `document_status.go`: generic methods for any form (phase 0A, design: `docs/superpowers/specs/2026-12-25-integration-hub-phase0-design.md`): `Query`, `FindByExternalNo`, `Create`, `Update`, `Submit`, `Audit`, `UnAudit`, `Statuses`. `Form` carries the key and number fields because base data differs from bills. `Create` looks the external number up before saving and again after an unknown outcome. `Update` refuses an empty or zero ID and the number field. The sync above does not use them yet; sales orders only share the internal `save`.
- One `HTTPClient` runs one request at a time.
- `kingdee_client.go` (`NewKingdeeClient`) builds a client from a saved connection; `cmd/kingdee-smoke` checks the generic methods against a test account (`docs/integration-joint-test.md`, step 8). It is not in the release package.
- `transport.ErrNotImplemented` remains for future connectors; no current method returns it.

- Sales orders are pulled from Lingxing by updated-time cursor and filtered to shipped/completed orders by the Lingxing connector boundary.
- Lingxing sales orders create or backfill Kingdee sales orders by external order number.
- Warehouses are pulled from Kingdee by updated-time cursor and filtered to enabled ordinary warehouses by the Kingdee connector boundary.
- Kingdee warehouses are upserted into Lingxing and then written to the warehouse mapping table before the sync record is marked successful.
- Materials are pulled from Kingdee by updated-time cursor and filtered to enabled sellable ordinary materials by the Kingdee connector boundary.
- Kingdee materials are upserted into Lingxing product/SKU data and then written to the material mapping table before the sync record is marked successful.
- A successful material record is reopened when Kingdee's modify time is newer than the record's `source_updated_at` (`SyncedVersion` / `ClaimRecordVersion`, 1 ms tolerance for database rounding), with a fresh retry count. Sales order and warehouse records are never reopened.
- Sync records use profile-scoped idempotency keys and statuses to avoid duplicate target documents across repeated runs.
- Cursors advance only when a batch has no failed records and no record that was skipped while still failed/retrying/claimed, so failed records are pulled again later.
- A record left in `processing` by a dead process is failed with code `interrupted` and due at once by the next scheduler tick after 10 minutes (`ReleaseInterruptedRecords`), even with every automatic plan off.
- Failed records store stable error codes, retry counts, next retry time, and payload summaries.
- Retry jobs list due failed/retrying records and summarize due counts by sales order, warehouse, and material sync type.

Automatic sync (design: `docs/superpowers/specs/2026-12-16-kingdee-lingxing-scheduled-sync-design.md`):

- Plans live in `kdlx_schedules` (`KingdeeLingxingSchedule`), one row per type: the three sync types plus `retry`. All disabled by default; intervals limited to 5/10/30/60/1440 minutes.
- `kingdee_lingxing_schedule.go`: `List` seeds missing rows; `Update` (enable → due now; interval change never delays the next run; disable clears it); `ClaimDue` claims with a conditional update on `next_run_at` so a doubled tick runs a plan once; `RecordResult` returns the replaced status.
- `kingdee_lingxing_scheduler.go`: `Tick` dispatches each claimed plan in its own goroutine with a 30-minute timeout, through `ScheduleRunner` (`Run` with trigger `scheduled`, or `Retry` with an empty request). Not-configured runs record `skipped_not_configured`, write no run log and warn once per streak. `Stop` cancels running syncs.
- `initialize/timer.go` registers one `KingdeeLingxingScheduler` cron (`0 * * * * *`) after clearing it, so `Reload()` does not duplicate it; `main.go` calls `initialize.StopTimers()` after the HTTP server shuts down.
- `SyncErrorMessage` (service) is the single source of operator-facing sync error text for the API and the scheduler.

## Access and pages

- `service/integration/provision.go` is the manifest of integration APIs, menus (`integration` → `integrationConnections`, `integrationMappings`, `integrationSync`) and authority policies. Fresh installs use it from `source/system`; existing deployments run `cmd/integration-provision`.
- Frontend pages live in `web/src/view/integration/`.

## Deferred work

- Cron expressions or fixed times of day for automatic sync (only fixed intervals).
- Full field-mapping designer.
- Multiple active synchronization profiles running in parallel.
- GVA plugin packaging.
- Lingxing multi-platform (non-Amazon) orders; Kingdee sales order submit/audit; creating Lingxing warehouses (no OpenAPI).
- Mapping deletion (use `isActive`).
