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

The synchronization descriptions below describe service-level behavior tested with fake clients. Business connector methods, manual sync handlers, result query handlers and scheduled/retry dispatch remain incomplete; authentication support alone does not make synchronization operational.

- Sales orders are pulled from Lingxing by updated-time cursor and filtered to shipped/completed orders by the Lingxing connector boundary.
- Lingxing sales orders create or backfill Kingdee sales orders by external order number.
- Warehouses are pulled from Kingdee by updated-time cursor and filtered to enabled ordinary warehouses by the Kingdee connector boundary.
- Kingdee warehouses are upserted into Lingxing and then written to the warehouse mapping table before the sync record is marked successful.
- Materials are pulled from Kingdee by updated-time cursor and filtered to enabled sellable ordinary materials by the Kingdee connector boundary.
- Kingdee materials are upserted into Lingxing product/SKU data and then written to the material mapping table before the sync record is marked successful.
- Sync records use profile-scoped idempotency keys and statuses to avoid duplicate target documents across repeated runs.
- Cursors advance only when a batch has no failed records, so failed earlier records are not skipped by later successful records.
- Failed records store stable error codes, retry counts, next retry time, and payload summaries.
- Retry jobs list due failed/retrying records and summarize due counts by sales order, warehouse, and material sync type.

## Deferred work

- Frontend configuration, mapping, and log pages.
- Runtime cron editing from UI.
- Full field-mapping designer.
- Multiple active synchronization profiles running in parallel.
- GVA plugin packaging.
- External business connector request signing and document payloads, session/token reuse for business calls.
- Wiring manual sync, run/record queries, scheduled execution and retry dispatch to the existing service implementations.
