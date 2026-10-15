# Demand: Kingdee Cloud and Lingxing ERP Synchronization

## User Request

The user wants to develop functionality for Kingdee Cloud Starry Sky and Lingxing ERP, starting with synchronization of sales orders and warehouses.

## Working Interpretation

Plan and then implement an integration module in the existing gin-vue-admin codebase that connects Kingdee Cloud Starry Sky/K3Cloud with Lingxing ERP. The first implementation scope is sales order synchronization and warehouse synchronization.

## Initial Planning Scope

This conversation starts with design/architecture brainstorming before implementation. Key points still to clarify:

- Sales order sync direction is Lingxing ERP → Kingdee Cloud Starry Sky.
- Warehouse sync direction is Kingdee Cloud Starry Sky → Lingxing ERP.
- First milestone delivery depth is a backend synchronization loop with simple management APIs: connection configuration, manual trigger, scheduled sync, sync logs, and retry support. Frontend pages are deferred.
- Sales orders are synchronized by updated-time incremental cursor, limited to shipped/completed orders for the first milestone.
- Warehouses are synchronized from Kingdee to Lingxing only when they are enabled ordinary warehouses in the first milestone.
- Materials are synchronized from Kingdee to Lingxing only when they are enabled sellable ordinary materials in the first milestone.
- Kingdee materials are created or updated in Lingxing as product/SKU master data in the first milestone.
- Lingxing sales orders are created in Kingdee as Kingdee sales orders in the first milestone.
- The first milestone uses strong idempotency, automatic retry, and manual rerun APIs. The idempotency key is based on source system, source business number/code, target system, and target document type.
- Kingdee and Lingxing connection credentials are stored in database configuration tables. Sensitive fields are encrypted at rest and masked in API responses.
- The first milestone supports multiple connection configurations, but only one default active configuration is used by synchronization jobs at a time.
- Field mapping uses built-in standard mappings plus database-configurable basic mapping items for customer, material, warehouse, currency, organization, and similar master data.
- Architecture approach is a standard backend integration module with synchronization jobs and intermediate state/log tables, not a lightweight direct-transfer script or a first-phase GVA plugin.
- Sync log requirements.

## Constraints

Follow the repository's existing Router -> API -> Service -> Model backend layering and keep external system connectors, mapping, synchronization jobs, logs, and monitoring responsibilities separated.
