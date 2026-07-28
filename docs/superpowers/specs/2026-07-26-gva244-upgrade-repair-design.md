# GVA 2.4.4 Upgrade High-Risk Repair Design

## Scope

Repair the upgraded `gin-vue-admin-2.4.4` project so the technical-stack upgrade is safe to run, deploy, and verify.

This repair is high-risk-first. It does not attempt broad cleanup or performance refactoring.

## Goals

- Restore production exposure controls for initialization and Swagger routes.
- Move mutation-capable system endpoints off public router groups unless they are explicitly required before login.
- Restore Docker/runtime configuration compatibility after the module/workdir upgrade.
- Fix auth-state regressions introduced by the Vue 3/Pinia request and user-store migration.
- Restore baseline verification commands for backend tests and frontend lint/build workflows.
- Keep frontend route and asset-base behavior compatible with common non-root deployments.

## Non-Goals

- Split large Vue components such as AI workflow pages.
- Optimize dictionary tree N+1 queries.
- Rework logger persistence into async queues.
- Batch version import database writes.
- Perform broad dependency cleanup beyond what is required for verification scripts.
- Migrate HRMS business modules.

## Backend Route Exposure Design

### Initialization Routes

`/init/initdb` and `/init/checkdb` must only register when initialization is explicitly enabled.

Implementation direction:

- Reintroduce system config fields for initialization exposure, matching the old deployment contract.
- In `server/initialize/router.go`, only call `systemRouter.InitInitRouter(PublicGroup)` when the config flag is enabled.
- Preserve `/base/*` public routes that are required for login/captcha/init checks only if their behavior is intentionally public.

### Swagger Routes

Swagger must only register when explicitly enabled.

Implementation direction:

- Reintroduce a system config field for Swagger exposure.
- Guard `Router.GET(.../swagger/*any, ...)` behind that config field.
- Default the production/docker config to disabled unless the project has a documented reason to expose it.

### Public Mutation Endpoints

The following endpoints are mutation-capable or operational and should be private:

- `POST /skills/downloadOnlineSkill`
- `POST /autoCode/initMenu`
- `POST /autoCode/initAPI`
- `POST /autoCode/initDictionary`
- `GET /api/freshCasbin`

Implementation direction:

- Register these routes on the authenticated/casbin-protected router group.
- Keep public only those endpoints that are necessary before login or initialization.
- Ensure Swagger comments do not imply public access when the endpoint is protected.

## Docker and Configuration Design

### Environment Overrides

The upgraded backend currently reads the config file path from environment but does not apply per-setting environment overrides. Docker Compose still supplies `GVA_MYSQL_*`, `GVA_REDIS_*`, feature flags, and JWT settings.

Implementation direction:

- Restore an `applyEnvOverrides` step after config unmarshal and after config reload.
- Cover at least:
  - `GVA_JWT_SIGNING_KEY`
  - `GVA_MYSQL_PATH`
  - `GVA_MYSQL_PORT`
  - `GVA_MYSQL_DBNAME`
  - `GVA_MYSQL_USERNAME`
  - `GVA_MYSQL_PASSWORD`
  - `GVA_REDIS_ADDR`
  - `GVA_REDIS_PASSWORD`
  - `GVA_REDIS_DB`
  - `GVA_ENABLE_INITDB`
  - `GVA_ENABLE_SWAGGER`
  - `GVA_ENABLE_CORS`
- Keep YAML as the default source and environment variables as deployment overrides.

### Docker Volume Paths

The server Dockerfile now runs under `/go/src/github.com/flipped-aurora/gin-vue-admin/server`, while `docker-compose.yaml` still mounts old paths.

Implementation direction:

- Change uploads/logs volume paths to the new server workdir.
- Keep named volumes unchanged so existing compose structure remains recognizable.

## Authentication Design

### Frontend Reload Logout Signal

GVA failure responses may include `data.reload === true` to indicate the client must clear auth state.

Implementation direction:

- In `web/src/utils/request.js`, handle `response.data.data.reload` in the non-zero GVA response branch.
- Call the Pinia user store cleanup/logout path before returning or rejecting the response.
- Avoid duplicate modal loops for repeated auth failures.

### Cookie Token Cleanup

The Pinia user store reads from both local storage and the `x-token` cookie, but cleanup currently does not remove the named cookie.

Implementation direction:

- Update `ClearStorage()` to explicitly remove `x-token`.
- Keep localStorage token cleanup.
- Ensure login writes the same cookie key that cleanup removes.

### Backend JWT Validity

The upgrade commented out the deleted/disabled-user check and no longer invalidates old tokens when refreshing in multipoint mode.

Implementation direction:

- Restore deleted/disabled-user handling in the JWT middleware using existing service and blacklist APIs.
- When token refresh occurs under multipoint mode, blacklist or otherwise invalidate the previous token before/when storing the new token.
- Preserve existing response shape and `reload` signal for invalid auth state.

## Frontend Routing and Deployment Design

### `/layout/404`

The route guard still redirects authenticated unmatched routes to `/layout/404`, but the dynamic layout child route is no longer appended.

Implementation direction:

- Prefer restoring the hidden `404` child route under the dynamic layout route, matching the guard's existing behavior.
- If the target framework has a better central 404 route, update the guard and tabs behavior consistently instead.

### Vite `base`

`vite.config.js` currently hardcodes `base = '/'`, while the old Vue CLI config used relative deployment.

Implementation direction:

- Make Vite base configurable through an environment variable.
- Default to a relative-compatible value unless project deployment docs require root-only hosting.
- Keep SVG/build plugins using the same base value.

## Verification Design

Run backend verification:

```bash
cd gin-vue-admin-2.4.4/server && go test ./...
```

Expected result after repair: exit 0.

Run frontend verification:

```bash
cd gin-vue-admin-2.4.4/web && npm run lint
cd gin-vue-admin-2.4.4/web && npm run build
```

Expected result after repair:

- `npm run lint` exists and runs ESLint.
- `npm run build` succeeds if dependencies are installed.
- If dependencies are missing, report the dependency installation blocker explicitly instead of claiming build success.

## Risks and Mitigations

- Restoring auth checks may add DB work to each request. Keep the existing project pattern first; optimize later only if measured as a bottleneck.
- Moving endpoints from public to private may require frontend API calls to include auth. The existing frontend request utility already sends auth tokens, so expected admin flows should continue working.
- Environment override parsing must be conservative: invalid integers/bools should not silently corrupt config. Log or ignore invalid override values.
- The workspace is not a git repository, so this design cannot be committed through git unless the user initializes or provides a repository context.
