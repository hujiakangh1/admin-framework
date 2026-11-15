## Context

See proposal.md. Gin uploads and Vue controls already support public local files. The existing OSS interface is retained. Uncommitted upload-response improvements are input to this change.

## Goals / Non-Goals

Goals: enforce bounded uploads, reliable disk/database state, public/private separation and lifecycle management without a new service.
Non-goals: changing deployment infrastructure, migrating legacy objects automatically, introducing universal business sharing ACLs or committing user files.

## Decisions

- Keep public local URLs under the existing Local.Path; private root defaults to a sibling of StorePath beneath the uploads volume. Use validated relative date/UUID keys, atomic publication and bounded thumbnails. Reject unsafe root overlap.
- Add upload policy configuration with safe defaults; use content inspection and image dimensions. Limit HTTP bodies before multipart parsing and enforce actual file bytes in storage validation.
- Extend file metadata additively with fileId alias, size, mime, dimensions, ownerId, storage, scene, visibility, status, expiry and thumbnail keys. Legacy empty provenance uses current backend only as a documented fallback; legacy public records remain active.
- POST upload accepts scene, visibility, temporary and classId. Deprecated noSave=1 means registered temporary upload. Generic attachments default private; public media remain compatible. Unsupported private cloud storage is rejected explicitly.
- Add JWT-protected policy/download/commit/release routes with service-level ownership checks. No new Casbin seed is required for these self-service operations. Private downloads use authenticated Blob requests; public media use static URLs. Existing media-management routes retain Casbin and gain ownership filtering for private objects.
- Add attachment references and transactionally bind announcement file IDs and embedded managed URLs on save. Resolve existing blog URL uses conservatively when checking deletion/expiry to protect legacy content. Generic commit retains owner files but does not invent a business association.
- Temporary expiry is 24 hours. A cron task deletes only expired unreferenced temporary records and retries pending deletion. Never sweep unknown legacy objects. Mark deletion pending before removing disk content, then delete the record; block concurrent binding of pending files.
- Storage interfaces: PolicyFor(scene)(Policy,error), Policies(), Validate(header,scene)(Metadata,error), Local{Private bool}, LocalRoot(private)(string,error), LocalObjectPath(key,private)(string,error), GenerateThumbnail(key,private), NewOssWithType(type)(OSS,error).
- Service interface: UploadManagedFile(header,UploadOptions)(file,error), UploadOptions{OwnerID,Scene,Visibility,Temporary,ClassID}. Resumable uploads finalize through this service and keep the returned FileID on the session.
- Frontend registration includes fileId in attachment values. Existing name/url values stay readable; model changes are synchronized by stable UID. Shared policy replaces inconsistent hardcoded limits; preserve current response validation fixes.

## Risks / Trade-offs

- Existing public attachments remain public until explicitly migrated; guessing privacy would break published links. Document this.
- Ownership alone does not grant private attachment access to announcement readers; maintain owner-only access until a business sharing policy is deliberately added.
- Filesystem and SQL cannot share a transaction; compensating deletion and retry state bound inconsistency.
- Existing unknown/noSave objects cannot safely be auto-deleted. Cleanup operates only on tracked records.
- Backend credentials/config changes can still make old cloud objects unavailable. Recording backend type preserves selection, not historical credentials.

## Migration Plan

Back up database and uploads together; migrate additive file/reference/session fields (AutoMigrate or documented SQL when disabled), deploy API then UI with matching proxy limits. Persist the entire uploads parent. Validate public legacy URLs, owner private download, rejected uploads and expired cleanup. Roll back application without deleting added columns or relocating legacy objects.
