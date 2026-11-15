## Why
Local uploads already work, but content validation, ownership, private downloads, registration and chunk handling are inconsistent. Make local disk a managed attachment service while preserving existing public blog media.

## What Changes

- Enforce scene-specific size/content policies and request limits.
- Store random dated local objects, keep private files outside the public root and generate thumbnails.
- Register every upload with provenance and ownership, add controlled downloads and temporary cleanup.
- Associate saved announcement attachments and prevent deletion of referenced files.
- Unify frontend validation and errors; integrate and harden resumable uploads.
- Document migration, backup and recovery; regenerate affected Swagger output.
- **BREAKING**: new generic attachments default to private; unsupported content is rejected. Existing public URLs stay valid.

## Capabilities

### New Capabilities
- `managed-attachments`: validated storage, ownership, lifecycle, downloads and resumable uploads.

### Modified Capabilities
None.

## Impact

Go upload/config/model/service/API/router/timer code, announcement persistence, Vue upload components, Nginx and operations documentation. Additive database fields/reference table; no new runtime service. Preserve existing uncommitted upload-response fixes. No commit, push or deployment is included.
