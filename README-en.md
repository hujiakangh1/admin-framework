# Enterprise Integration Platform

An integration platform for enterprise business and IT administrators. It
connects business systems through a unified approach, orchestrates data flows,
and continuously governs integration tasks in production.

[Chinese](./README.md)

## Platform Overview

Enterprise Integration Platform helps teams establish configurable, observable,
and traceable connections between business systems. It brings connectors, data
mapping, workflow orchestration, and runtime governance into one place, making
cross-system data movement and automation easier to manage.

## Core Capabilities

- **Connectors and credential management**: Provides a consistent abstraction
  for API, Webhook, database, and file integrations, with credentials isolated
  by integration configuration. Available connectors depend on deployment and
  configuration; the platform does not claim complete coverage of every vendor
  API.
- **Data mapping and orchestration**: Supports field transformations,
  conditions, routing, scheduled or event triggers, and multi-step workflows.
- **Reliable runtime**: Records task execution states and provides retry and
  idempotency handling for recoverable failures.
- **Operational observability**: Covers task state, duration, success rate, and
  error details, with alerting capabilities. Alert thresholds and delivery
  methods are configured by the deployment environment.
- **Access control and auditing**: Uses role-based permissions to control
  access and retains traceable operational and execution audit records.

## Typical Scenarios

- Synchronize master data, orders, inventory, and customer records across
  multiple systems.
- Connect approval, ticketing, sales, finance, and operations processes into
  cross-system automation.
- Bring external data into internal systems through schedules or event triggers.
- Monitor critical integrations centrally, diagnose failures, and retry
  recoverable tasks.

## Supported Integration Types

The platform provides a unified access model for:

- API integrations
- Webhook event integrations
- Database integrations
- File integrations

The actual available integrations depend on configured connectors,
authentication credentials, and the target system's exposed capabilities.

## Platform Architecture

```mermaid
flowchart LR
  A[Source business systems] --> B[Connector layer]
  B --> C[Integration orchestration layer]
  C --> D[Runtime and governance layer]
  D --> E[Target business systems]
```

## Integration and Runtime Lifecycle

1. Configure connectors and credentials, then confirm the access boundaries of
   source and target systems.
2. Define field mappings, conditions, routes, and scheduled or event triggers.
3. Publish and run the integration workflow while recording task status and
   results.
4. Use monitoring and audit data to locate exceptions; retry recoverable tasks
   while preserving idempotent processing.

## Security and Governance

- Keep integration credentials separate from business configuration so workflow
  definitions do not expose sensitive data.
- Assign role-based access to limit administration of connectors, workflows,
  and runtime data.
- Retain audit trails for configuration changes, execution records, and
  exception handling to support investigation and accountability.
- Complete deployment configuration in accordance with organizational network,
  identity, data classification, and compliance requirements.

## Quick Start

Run backend commands from `server/`:

```bash
cd server
go run main.go
```

The frontend uses the repository's `pnpm-lock.yaml` to lock dependency
versions. Run these commands from `web/`:

```bash
cd web
pnpm install --frozen-lockfile
pnpm run dev
```

Create a production build:

```bash
cd web
pnpm run build
```

## Technology Stack

- Backend: Go 1.24.0 (toolchain 1.24.2), Gin 1.10.0, and GORM 1.25.12
- Frontend: Vue 3.5.34, Element Plus 2.13.7, and Vite 6.4.2
- Platform foundation: Gin, Vue 3, JWT, Casbin, Swagger, Viper, and Zap

## Project Structure

```text
server/                 Go + Gin API
  api/v1/               API endpoints
  service/              Business services
  model/                Data models
  router/               Routing
  middleware/           Middleware
  initialize/           Initialization logic
  docs/                 Swagger output
web/                    Vue 3 + Vite management interface
  src/api/              Frontend API clients
  src/components/       Shared components
  src/view/             Page views
  src/pinia/            Pinia state
  src/router/           Frontend routing
```

## API Documentation

Swagger output is stored in `server/docs/`. After updating API annotations,
run this command from `server/`:

```bash
swag init
```

After the backend starts, generated API documentation is available at
`/swagger/index.html`.

## Development and Contribution

- Backend: run `go test ./...` from `server/`; run `gofmt` or `go fmt ./...`
  before committing.
- Frontend: run `pnpm run lint` and `pnpm run build` from `web/`.
- Keep the backend layering as `Router -> API -> Service -> Model`, and follow
  the existing frontend formatting rules.
- Use commit messages in the form `[file name]: summary`. Open pull requests
  against `develop`, including the change context and verification results.

## License and Acknowledgements

This project is licensed under the [Apache License 2.0](./LICENSE). It is built
on the technical foundation of
[Gin-Vue-Admin](https://github.com/flipped-aurora/gin-vue-admin); we appreciate
its open-source contribution.
