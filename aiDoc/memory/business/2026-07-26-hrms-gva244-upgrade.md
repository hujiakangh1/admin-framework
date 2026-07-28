# Demand: GVA 2.4.4 Technical Stack Upgrade

## User Request

Refactor and upgrade the GVA 2.4.4 project according to the HRMS version's technical baseline.

## Scope Clarification

The user clarified that upgrading the frontend and backend technical stack is enough. HRMS business functionality does not need to be migrated.

## Working Interpretation

Use the sibling `HRMS` project only as the target reference for framework and infrastructure:

- backend: Go 1.14-era GVA to Go 1.24-era GVA foundation
- frontend: Vue 2 + Vue CLI + Element UI to Vue 3 + Vite + Element Plus
- preserve platform functions such as login, permissions, menu, dictionary, users, roles, API management, file upload, and system tools where practical

Do not migrate:

- HR modules
- attendance modules
- payroll / compensation performance modules
- Lark/K3 sync
- country/currency business modules

## First Deliverable

Update migration planning and durable project documentation to reflect pure technical stack upgrade scope before runtime-code changes.

## Open Decision

Before replacing runtime code, confirm or create a rollback point because the target directory is not currently a valid git repository.

