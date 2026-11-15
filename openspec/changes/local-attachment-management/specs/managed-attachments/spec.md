## Purpose

Provide validated and traceable image and attachment uploads using persistent local disk, with public media compatibility and controlled private downloads.

## ADDED Requirements

### Requirement: Enforce upload policy
The system SHALL validate actual content and bytes against scene policies: image 5 MiB, richtext 10 MiB and attachment 20 MiB by default. Client MIME declarations SHALL NOT grant acceptance. Active content and excessive image dimensions SHALL be rejected.

#### Scenario: Spoofed or oversized upload
- **WHEN** a caller bypasses frontend checks with disguised or oversized content
- **THEN** the server rejects it without leaving a published object or attachment record

### Requirement: Managed local objects
The system SHALL use non-colliding keys, atomic publication and private storage outside the public root, keep existing public paths valid and generate bounded raster thumbnails.

#### Scenario: Concurrent same-name uploads
- **WHEN** two callers upload a file with the same original name
- **THEN** both objects have distinct keys and intact contents

### Requirement: Ownership and lifecycle
Every successful upload SHALL return a persisted file ID and metadata including ownership, visibility and storage provenance. Temporary files SHALL expire after 24 hours unless retained or referenced. Existing legacy records SHALL remain active and public. Private content SHALL only be downloaded by its owner; a business integration may explicitly grant additional access.

#### Scenario: Private download by another account
- **WHEN** another account requests a private attachment by ID
- **THEN** no content or private filesystem path is returned

#### Scenario: Saved and abandoned uploads
- **WHEN** an announcement is saved successfully
- **THEN** referenced uploads are retained and protected against direct deletion
- **WHEN** temporary uploads remain unreferenced past expiration
- **THEN** cleanup removes their objects and records and preserves referenced and legacy files

### Requirement: Recoverable writes and deletion
The system SHALL clean up unsuccessful writes and database-registration failures and retain retryable deletion state when filesystem removal fails. Deletion SHALL resolve authoritative metadata and reject referenced files.

#### Scenario: Storage configuration changes
- **WHEN** a recorded object is deleted after the configured backend changes
- **THEN** the backend recorded on that object is selected

### Requirement: Resumable integrity
The system SHALL isolate chunk sessions by owner, bound requests and total sizes, verify ordered complete chunks and final checksum, and return the same managed attachment on completion retries.

#### Scenario: Missing chunks or repeated completion
- **WHEN** completion is requested with missing or corrupt chunks
- **THEN** the upload fails without publishing incomplete content
- **WHEN** a completed upload is finalized again
- **THEN** the original managed attachment is returned without duplicate bytes or records

### Requirement: Consistent upload experience
Upload controls SHALL consume a shared policy, preserve file IDs, use current authentication, report server validation failures and download private attachments through authenticated requests.

#### Scenario: Concurrent upload failure
- **WHEN** one of several concurrent files fails
- **THEN** the failed item alone is removed or marked failed and successful uploads remain correctly associated
