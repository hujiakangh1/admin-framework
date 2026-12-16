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
- `connectors/kingdee`: login session with one re-login (`session.go`), paged `ExecuteBillQuery` (`query.go`), warehouses/materials (`masterdata.go`), sales order lookup by the configured `externalOrderNoField` and save-only creation (`sales_order.go`).
- `transport.ErrNotImplemented` remains for future connectors; no current method returns it.

- Sales orders are pulled from Lingxing by updated-time cursor and filtered to shipped/completed orders by the Lingxing connector boundary.
- Lingxing sales orders create or backfill Kingdee sales orders by external order number.
- Warehouses are pulled from Kingdee by updated-time cursor and filtered to enabled ordinary warehouses by the Kingdee connector boundary.
- Kingdee warehouses are upserted into Lingxing and then written to the warehouse mapping table before the sync record is marked successful.
- Materials are pulled from Kingdee by updated-time cursor and filtered to enabled sellable ordinary materials by the Kingdee connector boundary.
- Kingdee materials are upserted into Lingxing product/SKU data and then written to the material mapping table before the sync record is marked successful.
- Sync records use profile-scoped idempotency keys and statuses to avoid duplicate target documents across repeated runs.
- Cursors advance only when a batch has no failed records and no record that was skipped while still failed/retrying/claimed, so failed records are pulled again later.
- Failed records store stable error codes, retry counts, next retry time, and payload summaries.
- Retry jobs list due failed/retrying records and summarize due counts by sales order, warehouse, and material sync type.

## Access and pages

- `service/integration/provision.go` is the manifest of integration APIs, menus (`integration` → `integrationConnections`, `integrationMappings`, `integrationSync`) and authority policies. Fresh installs use it from `source/system`; existing deployments run `cmd/integration-provision`.
- Frontend pages live in `web/src/view/integration/`.

## Deferred work

- Runtime cron editing from UI.
- Full field-mapping designer.
- Multiple active synchronization profiles running in parallel.
- GVA plugin packaging.
- Lingxing multi-platform (non-Amazon) orders; Kingdee sales order submit/audit; creating Lingxing warehouses (no OpenAPI).
- Scheduled execution and automatic retry dispatch (manual retry is available).
- Mapping deletion (use `isActive`).
