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
- `POST /sync/salesOrder/run`: manually trigger sales-order sync. First milestone returns a placeholder run response until runtime clients are wired from saved default configurations.
- `POST /sync/warehouse/run`: manually trigger warehouse sync. First milestone returns a placeholder run response until runtime clients are wired from saved default configurations.
- `POST /sync/material/run`: manually trigger material sync. First milestone returns a placeholder run response until runtime clients are wired from saved default configurations.
- `POST /sync/retry`: trigger retry handling for due failed records. First milestone route binds the request and returns trigger success; full dispatch wiring is deferred.
- `GET /sync/logList`: paginated run logs. First milestone returns an empty placeholder page.
- `GET /sync/recordList`: paginated sync records. First milestone returns an empty placeholder page.
- `GET /sync/record`: sync record detail. First milestone returns an empty placeholder object.

## Sensitive fields

The backend never returns raw `appSecret`, `username`, or `password`. Configuration responses contain masked display values only. Sensitive values are encrypted before persistence by the configuration service.

Runtime save/test operations require `INTEGRATION_SECRET_KEY` (16/24/32 bytes). There is no built-in key fallback. Listing uses `****` for populated encrypted credentials without decrypting them. AppKey remains masked. Empty fields or returned masks preserve existing credentials during edits; changing `systemType` requires a new record. Configuration save audit records omit request/response bodies.

Connection URLs must be absolute HTTP(S) URLs without userinfo, query or fragment. `extraConfigJson` accepts only Kingdee `authMode` (`app`/`password`) and `lcid` options; Lingxing uses an empty object. Old unsafe URLs or unsupported options are not echoed by listing. Authentication requests time out after at most 30 seconds, honor cancellation and do not follow redirects. Detailed setup and old-ciphertext migration: `docs/integration-connections.md`.

## Configuration rules

- `systemType` is `kingdee` or `lingxing`.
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

## First milestone notes for frontend work

- Backend management routes exist under the private router stack.
- Connection configuration and mapping endpoints are the first endpoints suitable for a frontend page.
- Manual sync, retry, run-log, and record-list routes are backend contract placeholders until runtime connector construction and query APIs are fully wired.
- Use the route prefix and response shapes above when adding frontend API wrappers.
