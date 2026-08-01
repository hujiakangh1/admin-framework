# Enterprise Integration Platform README Design

## Purpose

Replace the outdated and improperly encoded root documentation with a bilingual
product README for an enterprise system integration platform. The primary
audience is enterprise business and IT administrators. The README must explain
the platform's business value before its implementation details.

## Scope

- Rewrite `README.md` in Chinese.
- Rewrite `README-en.md` in English with equivalent structure and meaning.
- Treat system connectors, data mapping and orchestration, runtime monitoring,
  alerting, retry handling, and auditing as available platform capabilities.
- Retain accurate local setup, API documentation, development, contribution,
  technology foundation, and Apache-2.0 license information.

## Out Of Scope

- Changes to application behavior, APIs, frontend pages, or deployment files.
- Claims that every vendor endpoint or notification provider is prebuilt.
- Replacing the project's existing license or removing attribution to the
  Gin-Vue-Admin technical foundation.

## Content Strategy

The README uses a product-first, technical-supporting structure:

1. Platform overview and concise value proposition.
2. Core capabilities: connectors, credential management, mapping, orchestration,
   scheduling, monitoring, alerting, retries, permissions, and audit trails.
3. Typical business scenarios and groups of connectable enterprise systems.
4. A Mermaid architecture diagram and the administrator lifecycle from
   configuration through exception handling.
5. Security and governance responsibilities.
6. Accurate setup, technology stack, project structure, Swagger, and development
   instructions.

The English README has matching sections, claims, commands, and architecture
diagram. It uses natural enterprise-software language rather than a literal
translation.

## Capability Boundaries

- Connectors provide a consistent abstraction for API, Webhook, database, and
  file-based integration. They do not promise complete coverage for every vendor
  API.
- Data mapping and orchestration cover field transformations, conditions,
  routing, scheduled or event triggers, and multi-step workflows.
- The runtime records execution states and handles retries and idempotency.
- Monitoring covers status, duration, success rate, error details, and alerts,
  without inventing thresholds or delivery channels.
- Security language covers credential isolation, role-based access, and
  traceable audit logs without exposing implementation details.

## Architecture Diagram

```mermaid
flowchart LR
  A[Source business systems] --> B[Connector layer]
  B --> C[Integration orchestration layer]
  C --> D[Runtime and governance layer]
  D --> E[Target business systems]
```

## Technical Accuracy

Commands and version references will be derived from the repository:

- Go 1.24.0 with the Go 1.24.2 toolchain.
- Gin 1.10.0 and GORM 1.25.12.
- Vue 3.5.34, Element Plus 2.13.7, and Vite 6.4.2.
- Backend commands run from `server/`; frontend commands run from `web/` and use
  the checked-in pnpm lockfile.

The rewrite removes the obsolete Go 1.14, Vue 2, Element UI, demo account,
external community, donation, and old branch material.

## Verification

- Confirm both README files render as valid Markdown.
- Verify referenced local paths, commands, and technology versions against the
  repository manifests.
- Compare Chinese and English headings and capability coverage for parity.
- Check that no obsolete product links, deprecated versions, or corrupted text
  remain in either file.
