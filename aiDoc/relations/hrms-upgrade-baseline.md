# Technical Stack Upgrade Baseline

## Current Finding

The workspace contains two sibling projects:

- `../HRMS`: a newer gin-vue-admin-derived project that can be used as a technical stack reference.
- `.`: the target `gin-vue-admin-2.4.4` project, still on the old GVA 2.4.4-era stack.

The requested scope is technical stack upgrade only. HRMS business modules must not be migrated.

## Stack Delta

| Area | GVA 2.4.4 target | HRMS/newer baseline | Upgrade decision |
| --- | --- | --- | --- |
| Backend module | `gin-vue-admin` | `github.com/flipped-aurora/gin-vue-admin/server` | Move platform code to newer module layout. |
| Go | `go 1.14` | `go 1.24.0`, toolchain `go1.24.2` | Upgrade toolchain and dependencies together. |
| Gin | `v1.6.3` | `v1.10.0` | Adopt newer routing/middleware conventions. |
| GORM | `v1.20.7` | `v1.25.12` | Re-test migrations and queries. |
| JWT | `dgrijalva/jwt-go` | `golang-jwt/jwt/v5` | Migrate auth code as part of platform system upgrade. |
| Redis | `go-redis/v6/v8` | `redis/go-redis/v9` | Align cache/session code during foundation upgrade. |
| Frontend | Vue 2 + Vue CLI + Element UI | Vue 3 + Vite + Element Plus + Pinia | Replace frontend foundation. |
| Build | `vue-cli-service` | `vite` | Adopt Vite config and env conventions. |

## Upgrade Principle

Use the newer HRMS project only as a reference for framework, build tooling, platform shell, and GVA infrastructure patterns.

Do not migrate these HRMS business areas:

- HR master data
- Attendance
- Payroll / compensation performance
- Country/currency business management
- Lark/K3 integrations
- Payroll audit fixes and menu restructuring

## Preserve Before Replacing

Before touching runtime code, inventory and preserve:

- `server/config.yaml`, `server/config.docker.yaml`
- root `docker-compose.yaml`
- `.env.production.example`
- local deployment settings and database configuration
- secrets outside source control

## Risks

- No valid git repository exists in the target directory, so create a backup or initialize git before runtime-code migration.
- The HRMS directory is a broken git worktree reference locally, so compare via file-level tools.
- Vue 2 to Vue 3 is not component-compatible; platform pages must be replaced or migrated.
- Copying HRMS wholesale would unintentionally migrate business functions, which is out of scope.

