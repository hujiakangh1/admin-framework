## Purpose

Enable administrators to securely save and edit Kingdee and Lingxing connection configurations and verify authentication against the configured systems before implementing business synchronization.

## ADDED Requirements

### Requirement: Authenticate saved connections
The system SHALL authenticate using the credentials of the requested saved configuration and SHALL report success only after a valid provider response. Authentication checks SHALL NOT create or modify business documents.

#### Scenario: Kingdee authentication
- **WHEN** an administrator tests a saved Kingdee connection with valid app or password credentials
- **THEN** the system calls the corresponding login endpoint and reports success only for LoginResultType 1

#### Scenario: Lingxing authentication
- **WHEN** an administrator tests a saved Lingxing connection
- **THEN** the system calls the token endpoint and requires both a successful provider status and a nonempty access token

#### Scenario: Failure or malformed response
- **WHEN** credentials are incomplete, the configuration is missing, the provider rejects authentication, or an HTTP request fails or returns malformed content
- **THEN** the check fails explicitly without revealing credentials, tokens, cookies or remote response bodies

### Requirement: Secure editable configuration
The system SHALL encrypt credentials with a deployment-supplied key. An edit that intentionally retains saved credentials SHALL submit `preserveSecrets=true` without credential values; otherwise it SHALL supply every existing credential again. The system SHALL reject `preserveSecrets` when the base URL changes, so saved credentials cannot be sent to a new endpoint. Response masks are presentation-only and are not preservation markers. It SHALL validate base URLs and supported authentication options before saving.

#### Scenario: Explicit credential preservation
- **WHEN** an administrator edits a saved configuration without changing its base URL and submits `preserveSecrets=true` with no credential values
- **THEN** the stored encrypted credentials remain unchanged

#### Scenario: Endpoint change
- **WHEN** an administrator changes a saved configuration's base URL
- **THEN** the request must supply every saved credential and cannot use `preserveSecrets`

#### Scenario: Missing or changed key
- **WHEN** the deployment key is absent or invalid, or stored credentials cannot be decrypted with it
- **THEN** the affected save or test operation fails explicitly rather than using a built-in key or empty credentials

#### Scenario: Invalid configuration
- **WHEN** a base URL contains credentials, a query or fragment, or unsupported options are supplied
- **THEN** saving is rejected without disclosing the invalid input in the response

### Requirement: Bound and isolate authentication requests
Authentication checks SHALL have a bounded duration, honor request cancellation, keep TLS verification enabled, and SHALL NOT forward credentials through redirects.

#### Scenario: Redirect or cancellation
- **WHEN** a provider redirects the authentication request or the request is canceled
- **THEN** the check stops with a safe error and does not authenticate against the redirect destination

### Requirement: Safe operation audit
Configuration writes SHALL retain operation metadata without persisting sensitive request or response bodies.

#### Scenario: Save credentials through management API
- **WHEN** an administrator saves a configuration, including a malformed request
- **THEN** the operation record contains actor, path, status and duration but no credential-bearing body
