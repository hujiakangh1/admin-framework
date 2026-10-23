## Context

See proposal.md. Existing HTTP clients only check a nonempty URL. The configuration service accepts injected testers but the API supplies nil testers. Configuration CRUD and AES-GCM v1 storage already exist; no new schema is needed.

## Goals / Non-Goals

Make saved configurations usable for bounded, authenticated connection checks. Preserve current response shapes and permit saving incomplete drafts; credentials required for authentication are validated before any network call. Authentication success does not assert business-document permissions. Business sync, token-refresh scheduling and UI pages remain separate changes.

## Decisions

- Keep HTTP protocol details in each connector. Add explicit in-memory credentials (never reuse encrypted model fields for plaintext). Kingdee supports `extraConfigJson.authMode` (`app` or `password`) and `lcid` (default 2052); absent mode selects app if AppKey exists, otherwise password. Use LoginByAppSecret or ValidateUser and require LoginResultType=1.
- Lingxing posts appId/appSecret as multipart/form-data to `/api/auth-server/oauth/access-token`; success requires code 200 (numeric or string) and a nonempty token. Do not expose or persist returned tokens in this phase.
- Build testers per saved configuration in the service boundary. Propagate context from HTTP requests. Use a 30-second deadline, bounded response reads and no redirects, preventing credentials from following a redirect. Preserve TLS certificate verification. Allow HTTP for private Kingdee deployments; document HTTPS as preferred.
- Validate absolute HTTP(S) base URLs without userinfo/query/fragment; preserve deployment path. Do not prohibit private addresses because private ERP deployment is the intended use. Limit configuration APIs to existing authenticated management permissions.
- Load `INTEGRATION_SECRET_KEY` only from the service environment, not the readable system configuration model. No fallback key. The public list reports configured encrypted fields as `****` without decrypting them. An edit retains encrypted credentials only with `preserveSecrets=true` and no submitted credentials; it must re-enter all saved credentials for endpoint changes. Response masks are never input preservation markers. Changing system type for an existing configuration is rejected. AppKey remains masked and must also survive round-trip edits.
- Parse only documented nonsecret options from extraConfigJson, reject unknown keys and invalid JSON. Empty options are permitted. Secrets belong in encrypted fields.
- Add an opt-in operation-record middleware variant that omits request/response bodies and private error details while retaining actor/path/status/timing. Use it only for the config-save routes, without changing auditing elsewhere.
- Database failures and missing keys must produce explicit API failures. Keep `{ok,message}` for authentication checks, with static guidance and numeric remote result codes rather than remote messages, tokens, cookies or request URLs.

## Risks / Trade-offs

- Existing ciphertext used the fixed development key → require re-entering saved credentials under a newly generated deployment key; no silent key fallback or automatic database writes.
- Customer-specific Kingdee version/authentication policies → support the two known modes; require a customer-environment authentication check before claiming production connectivity.
- Authentication may succeed while business permissions are missing → explicitly label connection checks as authentication checks.
- Existing clients may submit undocumented extraConfigJson → stricter validation is intentional and documented; migrate options to authMode/lcid.

## Migration Plan

Configure a stable 16/24/32-byte deployment key before using configuration writes or checks. Back up the configuration database and keep the deployment key with the deployment's protected secrets. Re-enter all populated credential fields on old records, then authenticate each connection. Rollback requires restoring the matching application, database and key together; never substitute the old development key for a new production key.

## Protocol References

- https://vip.kingdee.com/article/490771221039228672?productLineId=1 (ValidateUser protocol)
- https://open.kingdee.com/K3Cloud/Open/ApiCenterReportDetail.aspx (third-party application authorization fields)
- https://vip.kingdee.com/article/890687776901990912 (firsthand LoginByAppSecret request example)
- https://apidoc.lingxing.com/new/guides/new-instructions/ (token documentation entry)
- https://apidoc.lingxing.com/new/api-docs/Authorization/GetToken/ (multipart request and token response)
