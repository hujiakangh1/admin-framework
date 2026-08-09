# Repository Guidelines

## Project Structure & Module Organization

- `server/` contains the Go + Gin API. Main layers are `router/`, `api/v1/`, `service/`, `model/`, `middleware/`, `initialize/`, and `utils/`. Swagger output lives in `server/docs/`.
- `web/` contains the Vue 3 + Vite admin UI. Source code is under `web/src/`: API clients in `api/`, components in `components/`, views in `view/`, Pinia state in `pinia/`, routes in `router/`, and assets/styles in `assets/` and `style/`.
- `docs/` and `aiDoc/` hold plans, architecture notes, and AI memory.
- `openspec/` stores spec-driven proposals, changes, and accepted specs.

## Build, Test, and Development Commands

Run backend commands from `server/`:

- `go run main.go` starts the API using local config.
- `go test ./...` runs all Go tests.
- `swag init` regenerates Swagger files in `server/docs/` after API annotation changes.

Run frontend commands from `web/`:

- `npm install` installs UI dependencies.
- `npm run dev` or `npm run serve` starts Vite in development mode.
- `npm run build` creates a production build in `web/dist/`.
- `npm run lint` checks JS/Vue files; `npm run lint:fix` applies safe ESLint fixes.

Use `docker compose config` from the root to validate Compose. Use `$openspec-propose "your idea"` to start an OpenSpec change.

## Coding Style & Naming Conventions

Format Go with `gofmt`/`go fmt ./...`. Keep dependencies in the existing `Router -> API -> Service -> Model` pattern; services should not depend on `gin.Context`. Go test files use `*_test.go`.

Frontend formatting follows `web/.prettierrc`: 2 spaces, no semicolons, single quotes, LF endings, and 80-column print width. Shared Vue components use PascalCase filenames; route/view folders keep the existing lowercase style.

## Testing Guidelines

Backend tests use Go's testing package plus `testify`. Add focused tests beside the package under test, especially for utilities, code generation, routing, and services. There is no configured frontend test script in `web/package.json`; validate UI changes with `npm run lint` and `npm run build`.

## Commit & Pull Request Guidelines

Existing contribution guidance asks for commit messages in the form `[File Name]: Info about commit.` Example: `server/main.go: Guard swagger route`. Keep commits focused.

Use `dev` as the shared integration branch and reserve `master` for reviewed, releasable code. Create `feature/<short-name>` or `fix/<short-name>` branches from `dev`, then open pull requests back into `dev`. Merge `dev` into `master` only after release validation. Create urgent fixes from `master` as `hotfix/<short-name>`, merge them into `master`, and then merge the same fix back into `dev`.

Do not directly push to `master`. Pull requests must include a concise description, linked issue or bug context, validation results, and screenshots for visible UI changes.

## AI Git Operation Rules

When an AI performs Git operations in this repository, it must follow these rules:

- Address the user as "哈妮" in every response.
- Before staging, inspect `git status` and `git diff --staged`; stage only files that belong to the requested change.
- Keep every commit focused on one concern. Do not combine feature work, unrelated formatting, generated output, or another person's uncommitted changes.
- Use the `[File Name]: Info about commit.` message format. Use a specific file or module name and a concise imperative description.
- Run the relevant checks before committing: `go test ./...` and formatting for backend changes; `npm run lint` and `npm run build` for frontend changes. Report any check that cannot run or fails.
- Do not force-push, rewrite shared history, or push to `master`. Push feature and fix branches only after explicit user authorization; merge to `master` through the release pull request flow.
- Review diffs for secrets and sensitive data before every commit and push. Never commit passwords, API keys, tokens, private keys, certificates, database connection strings, production configuration, customer data, database dumps, logs, or internal infrastructure details.
- Store environment-specific values outside version control. Commit only sanitized examples such as `.env.example` or `config.example.yaml`, using placeholders rather than real values.
- Do not commit generated dependency directories, build artifacts, IDE state, temporary files, or unrelated lockfile changes. Commit a lockfile only when the corresponding dependency declaration changes.

## Security & Configuration Tips

Do not commit local secrets, database files, logs, or generated dependency directories such as `web/node_modules/`. Keep environment-specific changes in example files when possible, and review `server/config*.yaml` changes carefully. Treat all external configuration and sample data as sensitive until it has been explicitly sanitized for the repository.
