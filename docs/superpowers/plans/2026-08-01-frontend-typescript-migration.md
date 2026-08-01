# Frontend TypeScript Migration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add TypeScript support and type the frontend configuration, shared request path, user state, and dynamic-router state without converting Vue views.

**Architecture:** TypeScript will coexist with the current JavaScript through `allowJs`. Cross-cutting interfaces live in `src/types`, while the migrated request, API, and Pinia modules import those contracts. The Vite config becomes TypeScript and uses declarations for local JavaScript plugins, preserving current build behavior.

**Tech Stack:** Vue 3.5, Vite 6.2, Pinia 2.2, Vue Router 4.4, Axios 1.8, TypeScript, vue-tsc.

## Global Constraints

- Keep all existing `.vue` views and feature API modules as JavaScript in this phase.
- Retain the `@` alias, Vite environment variable names, API endpoints, storage keys, and dynamic-router behavior.
- Keep JavaScript compatibility with `allowJs`; do not introduce global `any` declarations.
- Preserve the existing request interceptor loading, token refresh, event-bus, and HTTP 401 behavior.
- Validate from `web/` with `npm run lint`, `npm run typecheck`, and `npm run build`.

---

## File Structure

- `web/package.json`: adds direct TypeScript tools and the type-check script.
- `web/package-lock.json`: locks the matching direct dev dependencies.
- `web/tsconfig.json`: compiler configuration for JavaScript/TypeScript coexistence and the `@` alias.
- `web/env.d.ts`: Vite environment declarations and local Vite-plugin module declarations.
- `web/src/types/api.ts`: API envelope, pagination, and indexable payload contracts.
- `web/src/types/user.ts`: login, user profile, authority, and settings contracts.
- `web/src/types/menu.ts`: server menu and dynamic route metadata contracts.
- `web/src/types/request.ts`: Axios request extensions for loading behavior.
- `web/vite.config.ts`: typed equivalent of the current Vite configuration.
- `web/src/utils/request.ts`: typed Axios client retaining existing interceptors.
- `web/src/api/user.ts`: typed user endpoint payloads and result envelopes.
- `web/src/pinia/modules/user.ts`: typed user state and action signatures.
- `web/src/pinia/modules/router.ts`: typed dynamic menu and route state.

### Task 1: Establish the TypeScript Toolchain

**Files:**
- Modify: `web/package.json`
- Modify: `web/package-lock.json`
- Create: `web/tsconfig.json`
- Create: `web/env.d.ts`

**Interfaces:**
- Produces: `npm run typecheck`, `ImportMetaEnv`, and module declarations that allow TypeScript to load local JavaScript Vite plugins.

- [ ] **Step 1: Add direct development dependencies and a type-check script**

Update the `scripts` and `devDependencies` sections:

```json
{
  "scripts": {
    "typecheck": "vue-tsc --noEmit"
  },
  "devDependencies": {
    "typescript": "^5.7.3",
    "vue-tsc": "^2.2.8"
  }
}
```

- [ ] **Step 2: Install the lockfile updates**

Run: `npm install --package-lock-only`

Expected: `web/package-lock.json` records TypeScript and vue-tsc as root dev dependencies without changing production dependency versions.

- [ ] **Step 3: Add the compiler configuration**

Create `web/tsconfig.json` with JavaScript compatibility, strict checking for TypeScript, JSON imports, Vite-oriented module resolution, and the project alias:

```json
{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "strict": true,
    "allowJs": true,
    "checkJs": false,
    "resolveJsonModule": true,
    "isolatedModules": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "noEmit": true,
    "baseUrl": ".",
    "paths": { "@/*": ["src/*"] }
  },
  "include": ["src/**/*.ts", "src/**/*.d.ts", "src/**/*.vue", "env.d.ts", "vite.config.ts"]
}
```

- [ ] **Step 4: Declare Vite variables and local plugins**

Create `web/env.d.ts` with the project's custom environment fields and declarations for the local `vitePlugin/componentName/index.js` and `vitePlugin/secret/index.js` modules:

```ts
/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BASE_API: string
  readonly VITE_BASE_PATH: string
  readonly VITE_SERVER_PORT: string
  readonly VITE_CLI_PORT: string
  readonly VITE_POSITION?: string
  readonly VITE_EDITOR?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

declare module './vitePlugin/componentName/index.js' {
  import type { PluginOption } from 'vite'
  const plugin: (outputFilePath: string) => PluginOption
  export default plugin
}

declare module './vitePlugin/secret/index.js' {
  export function AddSecret(value: string): void
}
```

- [ ] **Step 5: Verify the toolchain fails only on untyped migration targets**

Run: `npm run typecheck`

Expected: the command runs `vue-tsc`; failures identify missing declarations or TypeScript migration targets, not an absent compiler or unrecognized `.vue` file.

- [ ] **Step 6: Commit the toolchain task once the Git lock is clear**

Run: `git add web/package.json web/package-lock.json web/tsconfig.json web/env.d.ts && git commit -m "web: add TypeScript toolchain"`

Expected: only the four toolchain files are included in the commit.

### Task 2: Define Shared Frontend Contracts

**Files:**
- Create: `web/src/types/api.ts`
- Create: `web/src/types/user.ts`
- Create: `web/src/types/menu.ts`
- Create: `web/src/types/request.ts`

**Interfaces:**
- Consumes: Axios `InternalAxiosRequestConfig` and Vue Router `RouteMeta` types.
- Produces: `ApiResponse<T>`, `PageInfo`, `LoginPayload`, `UserInfo`, `MenuRecord`, and typed loading options imported by Tasks 3 through 5.

- [ ] **Step 1: Define API envelope and pagination contracts**

Create `web/src/types/api.ts`:

```ts
export interface ApiResponse<T = unknown> {
  code: number
  data: T
  msg: string
}

export interface PageInfo {
  page: number
  pageSize: number
  total?: number
}

export type RecordPayload = Record<string, unknown>
```

- [ ] **Step 2: Define user and menu contracts that match current field access**

Create contracts that include the fields read today by the user and router stores:

```ts
export interface Authority {
  authorityId?: string
  defaultRouter?: string
  [key: string]: unknown
}

export interface LoginPayload {
  username: string
  password: string
  captcha?: string
  captchaId?: string
}

export interface LoginResult {
  user: UserInfo
  token: string
}

export interface UserInfo {
  ID?: number | string
  uuid: string
  nickName: string
  headerImg: string
  authority: Authority
  originSetting?: Record<string, unknown>
  [key: string]: unknown
}

export interface MenuMeta {
  title?: string
  path?: string
  keepAlive?: boolean
  defaultMenu?: boolean
  btns?: unknown[]
  closeTab?: boolean
  [key: string]: unknown
}

export interface MenuRecord {
  path: string
  name: string
  hidden?: boolean
  btns?: unknown[]
  component?: string
  meta: MenuMeta
  children?: MenuRecord[]
  parent?: MenuRecord
}
```

- [ ] **Step 3: Extend Axios config locally for the existing loading options**

Create `web/src/types/request.ts` with module augmentation:

```ts
import 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    donNotShowLoading?: boolean
    loadingOption?: Record<string, unknown> & { persistLoading?: boolean }
  }
}
```

- [ ] **Step 4: Validate cross-module type imports**

Run: `npm run typecheck`

Expected: shared type modules compile with no missing dependency declarations.

- [ ] **Step 5: Commit the contracts task once the Git lock is clear**

Run: `git add web/src/types && git commit -m "web: add shared frontend types"`

Expected: the commit contains only reusable type contracts.

### Task 3: Migrate the Vite Configuration

**Files:**
- Delete: `web/vite.config.js`
- Create: `web/vite.config.ts`

**Interfaces:**
- Consumes: `ImportMetaEnv` from Task 1 and plugin declarations from `env.d.ts`.
- Produces: the same Vite server proxy, output chunking, plugins, and build options currently used by `npm run dev` and `npm run build`.

- [ ] **Step 1: Rename the Vite configuration to TypeScript and type its factory**

Use `defineConfig(({ mode }) => { ... })` and retain each current option. Type the environment returned by `loadEnv` as `ImportMetaEnv`; keep `path.resolve(fileURLToPath(new URL('.', import.meta.url)), './src')` for the `@` alias because `__dirname` is unavailable in an ES module TypeScript config.

```ts
import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '') as ImportMetaEnv
  return { resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } } }
})
```

- [ ] **Step 2: Preserve type-safe custom plugin loading**

Keep the current imports of `VueFilePathPlugin` and `AddSecret`; if their exports cannot be inferred from JavaScript, add narrow declarations in `env.d.ts` rather than loosening the config type.

- [ ] **Step 3: Run the production build**

Run: `npm run build`

Expected: Vite resolves `vite.config.ts`, generates the same vendor chunks, and completes without a configuration type error.

- [ ] **Step 4: Commit the configuration task once the Git lock is clear**

Run: `git add web/vite.config.ts web/vite.config.js web/env.d.ts && git commit -m "web: migrate Vite config to TypeScript"`

Expected: the commit removes only the JavaScript Vite config and adds its TypeScript equivalent.

### Task 4: Migrate the Request Client and User API

**Files:**
- Delete: `web/src/utils/request.js`
- Create: `web/src/utils/request.ts`
- Delete: `web/src/api/user.js`
- Create: `web/src/api/user.ts`

**Interfaces:**
- Consumes: `ApiResponse<T>`, `LoginPayload`, `UserInfo`, and Axios loading options from Task 2.
- Produces: a typed default Axios instance, `request<T>(config): Promise<T>`, `resetLoading(): void`, and typed `login`, `getUserInfo`, and user-management API functions with unchanged endpoint paths and HTTP methods.

- [ ] **Step 1: Convert the request module with explicit timer and loading types**

Model timers as `ReturnType<typeof setTimeout> | null`, the loading instance as `ReturnType<typeof ElLoading.service> | null`, and Axios errors as `AxiosError<ApiResponse<unknown>>`. Preserve the interceptor return values and response-unwrapping behavior.

```ts
let timer: ReturnType<typeof setTimeout> | null = null
let loadingInstance: ReturnType<typeof ElLoading.service> | null = null

export const request = <T>(config: AxiosRequestConfig): Promise<T> =>
  service.request<unknown, T>(config)

const getErrorMessage = (error: AxiosError<ApiResponse<unknown>>): string =>
  error.response?.data?.msg ?? error.response?.statusText ?? '请求失败'
```

- [ ] **Step 2: Type the user API inputs and responses without changing call signatures**

Make `login(data: LoginPayload)` return `Promise<ApiResponse<LoginResult>>`; make `getUserInfo()` return `Promise<ApiResponse<{ userInfo: UserInfo }>>`; retain broader `RecordPayload` inputs for endpoints whose backend payloads vary. Use the `request<T>` wrapper so API functions expose the interceptor's unwrapped runtime result rather than Axios's pre-interceptor response type.

```ts
export const login = (data: LoginPayload) =>
  request<ApiResponse<LoginResult>>({ url: '/base/login', method: 'post', data })
```

- [ ] **Step 3: Validate client behavior at compile and bundle time**

Run: `npm run typecheck && npm run build`

Expected: request and user API imports resolve to `.ts`, and the build contains no duplicate `.js` and `.ts` module path errors.

- [ ] **Step 4: Commit the request and user API task once the Git lock is clear**

Run: `git add web/src/utils/request.ts web/src/utils/request.js web/src/api/user.ts web/src/api/user.js && git commit -m "web: type request and user API"`

Expected: the commit contains no endpoint or runtime interceptor behavior changes.

### Task 5: Migrate User and Router Pinia Stores

**Files:**
- Delete: `web/src/pinia/modules/user.js`
- Create: `web/src/pinia/modules/user.ts`
- Delete: `web/src/pinia/modules/router.js`
- Create: `web/src/pinia/modules/router.ts`

**Interfaces:**
- Consumes: API responses and contracts from Tasks 2 and 4; Vue Router `RouteRecordRaw` and `RouteLocationNormalizedLoaded`.
- Produces: unchanged exported `useUserStore` and `useRouterStore` APIs with typed reactive state and action parameters.

- [ ] **Step 1: Type user-store state and actions**

Use `ref<UserInfo>(initialUserInfo)`, `ref<ReturnType<typeof ElLoading.service> | null>(null)`, and `LoginIn(loginInfo: LoginPayload): Promise<boolean>`. Preserve the user-store export names used by existing JavaScript callers.

```ts
const initialUserInfo: UserInfo = {
  uuid: '',
  nickName: '',
  headerImg: '',
  authority: {}
}
const userInfo = ref<UserInfo>(initialUserInfo)
```

- [ ] **Step 2: Type router records while preserving dynamic mutation**

Use a local route type extending `RouteRecordRaw` for the backend menu metadata. Keep `asyncRouters`, `topMenu`, `leftMenu`, and `routeMap` explicitly typed. Where `asyncRouterHandle` mutates route records, introduce a narrow adapter type rather than changing the helper in this phase.

```ts
type DynamicRoute = RouteRecordRaw & MenuRecord
const asyncRouters = ref<DynamicRoute[]>([])
const routeMap: Record<string, DynamicRoute> = {}
```

- [ ] **Step 3: Validate legacy imports and dynamic route compilation**

Run: `npm run lint && npm run typecheck && npm run build`

Expected: existing `.js` files continue importing `@/pinia/modules/user` and `@/pinia/modules/router` without import rewrites, and the production build succeeds.

- [ ] **Step 4: Commit the Pinia store task once the Git lock is clear**

Run: `git add web/src/pinia/modules/user.ts web/src/pinia/modules/user.js web/src/pinia/modules/router.ts web/src/pinia/modules/router.js && git commit -m "web: type user and router stores"`

Expected: the commit includes only the two converted stores.

### Task 6: Final Regression Verification and Migration Notes

**Files:**
- Modify: `README.md`

**Interfaces:**
- Consumes: completed TypeScript toolchain and core-module migrations.
- Produces: a concise contributor-facing note that TypeScript and JavaScript coexist and names the type-check command.

- [ ] **Step 1: Add a concise frontend validation note to the project README**

Add the following command under the frontend development commands, without replacing the project's product description:

```bash
cd web
npm run typecheck
```

- [ ] **Step 2: Run the complete validation suite**

Run: `npm run lint && npm run typecheck && npm run build`

Expected: all commands exit with code 0. Record any pre-existing lint failures separately; do not disable rules or type checks to make the command pass.

- [ ] **Step 3: Inspect the final change set**

Run: `git diff --check && git status --short`

Expected: no whitespace errors; only the planned TypeScript migration files and the README note are newly changed by this work.

- [ ] **Step 4: Commit the verification and documentation task once the Git lock is clear**

Run: `git add README.md && git commit -m "README.md: document TypeScript validation"`

Expected: the final commit documents the supported validation command only.
