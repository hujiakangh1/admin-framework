## 1. Storage and validation

- [x] 1.1 Test and implement scene policies, content/size checks and bounded image processing (`go test ./utils/upload`).
- [x] 1.2 Test and implement random atomic local objects, private roots, safe deletion and thumbnails (`go test ./utils/upload`).

## 2. Managed lifecycle and access

- [x] 2.1 Add metadata/reference migration and register every upload with failure compensation (`go test ./service/example`).
- [x] 2.2 Add request limits, ownership-scoped lists/mutations, policy and authenticated downloads (`go test ./api/v1/example ./router/example`).
- [x] 2.3 Bind saved announcement attachments, protect blog references and add expiration/deletion retry cleanup (`go test ./plugin/announcement/... ./service/example`).

## 3. Resumable uploads

- [x] 3.1 Test and implement bounded owner-scoped sessions, integrity checks and idempotent managed completion (`go test ./utils ./service/example ./api/v1/example`).

## 4. Frontend

- [x] 4.1 Unify policy, current token use, file IDs and safe concurrent response handling (`npm run test:unit`).
- [x] 4.2 Integrate private downloads, temporary removal, richtext and reliable image compression (`npm run lint`, `npm run build`).

## 5. Deployment and verification

- [x] 5.1 Document configuration/migration/backup and align proxy limits; attempt Compose validation (Docker unavailable; YAML and persistent-volume checks passed).
- [x] 5.2 Regenerate Swagger separately, format Go and run `go test ./...`, frontend unit tests/lint/build and OpenSpec validation (known unrelated Go failure recorded below).
- [x] 5.3 Review integrated changes, preserve unrelated work and report limitations without committing or deploying.

## Verification results (2026-11-12)

- Attachment-related Go suites passed: utils/upload, utils, service/example, service/blog, plugin/announcement/service, api/v1/example, initialize and router/blog.
- Full `go test ./...` was executed twice after integration. The pre-existing `utils/ast/TestPluginGenModel_Injection` fails because `server/plugin/gva/gen/main.go` does not exist, then panics. Its source is unchanged and the missing fixture is absent from HEAD. This unrelated suite is not reported as passing.
- Frontend: 11 test files / 74 tests passed; typecheck passed; lint has 0 errors and 17 existing warnings; production build passed with existing Browserslist/large-bundle warnings.
- Swagger regenerated with swag v1.16.4; existing route/document consistency test passed. OpenSpec strict validation and diff whitespace check passed.
- Docker CLI is not installed, so `docker compose config --quiet` could not execute. Compose YAML parsed successfully and the persistent uploads volume was confirmed. No container runtime or real-database/browser deployment test was performed.
- Independent review findings addressed: hourly chunk cleanup, reupload after completed-result deletion/expiry, and tokenized expiring processing leases for restart recovery. Scoped re-review passed. Private numeric download URL references use exact ID bindings, avoiding ID-prefix false positives; regression passed.
- No commit, push, production migration, service restart or deployment was performed.
