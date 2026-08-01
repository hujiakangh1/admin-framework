# Frontend TypeScript Migration Design

## Goal

Introduce TypeScript to the Vue 3 and Vite frontend through a safe, incremental
first phase. The phase must improve type safety for shared configuration,
networking, and state without requiring a bulk conversion of existing views.

## Scope

The first phase includes:

- TypeScript compiler and Vue type-checking support in `web/`.
- A `tsconfig.json` and Vite environment declarations that support JavaScript
  and TypeScript files living together.
- Migration of `vite.config.js` to `vite.config.ts`.
- Shared domain types for API envelopes, pagination, users, authorities, menus,
  routes, and request loading options.
- Typed versions of the request client, user API client, user Pinia store, and
  router Pinia store.
- A `typecheck` package script based on `vue-tsc --noEmit`.

The first phase deliberately excludes bulk conversion of `.vue` views,
form-generator code, feature-specific API modules, and unrelated refactoring.

## Compatibility Strategy

`allowJs` remains enabled so existing JavaScript and Vue SFCs continue to
compile while files move to TypeScript one module at a time. Strict TypeScript
checking is enabled for new TypeScript files. Compatibility boundaries use
specific unknown or indexable types where backend responses have variable
shapes; the migration must not introduce global `any` declarations.

The configuration retains the existing `@` alias and Vite environment variables
used by the dev-server proxy. Declaration files cover custom Vite environment
variables, JSON modules, and untyped local Vite plugins so type-checking does
not require changes to those implementation files.

## Module Boundaries

`src/types/` becomes the source of truth for cross-cutting types:

- `api.ts` defines backend response envelopes, pagination values, and common
  request payload structures.
- `user.ts` defines login, user profile, authority, and user settings models.
- `menu.ts` defines server menu records and the route metadata required by the
  dynamic-router store.
- `request.ts` augments Axios request config with the existing loading options.

The request client owns request headers, loading lifecycle, token renewal, and
error normalization. It exports a typed Axios instance while preserving the
current response interceptor behavior for legacy callers.

The user API module receives typed input and response signatures. The user
store consumes those types for `userInfo`, tokens, login results, and loading
handles. The router store types its dynamic menu records and route maps while
preserving current runtime mutation performed by the async-router helper.

## Data Flow

```text
Vue view (JavaScript or TypeScript)
  -> typed API client
  -> typed Axios request client
  -> backend API envelope
  -> typed Pinia state
  -> typed dynamic Vue Router records
```

Legacy JavaScript callers continue to use the same function names and runtime
response shape. TypeScript adds static validation only; it does not change
backend endpoints, storage keys, authorization rules, or redirect behavior.

## Error Handling

The migration preserves the current request error handling: loading state is
closed on request and response errors, HTTP 401 clears user state and routes to
the login page, and other network errors are emitted through the existing event
bus. Type annotations must model optional Axios error fields before accessing
them so type safety cannot hide a runtime error.

For backend response data that is untyped or varies by endpoint, callers must
narrow `unknown` data at the boundary or use a local, documented compatibility
type. No change may claim all responses share a field unless the backend contract
guarantees it.

## Validation

The first phase is accepted when all of the following pass from `web/`:

```bash
npm run lint
npm run typecheck
npm run build
```

The build validates that the new Vite TypeScript configuration preserves the
production bundle. Type-checking validates the migrated shared modules and
confirms remaining JavaScript files coexist with the TypeScript configuration.

## Follow-Up Migration Order

Future work should migrate API modules by domain, then their Pinia consumers,
then the associated Vue views. Each change should keep endpoint behavior stable
and run lint, typecheck, and build before merging.
