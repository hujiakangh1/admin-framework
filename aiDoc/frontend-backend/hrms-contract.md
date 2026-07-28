# Platform Frontend Backend Contract

## Response Shape

All upgraded platform APIs must keep GVA response conventions:

```json
{
  "code": 0,
  "data": {},
  "msg": "success"
}
```

Paginated list responses must keep:

```json
{
  "list": [],
  "total": 0,
  "page": 1,
  "pageSize": 10
}
```

## Route Registration

Backend route registration should include only platform modules:

- base/init public routes
- API management
- JWT/user/menu/system/version/casbin
- authority and button permissions
- dictionary and dictionary details
- operation/login/error logs where present
- file upload/download and platform examples where retained

Do not register HRMS business routers for HR, attendance, payroll, country, currency, or Lark/K3.

## Frontend API Rules

After frontend baseline upgrade, platform pages should use:

- `web/src/utils/request.js` for HTTP calls
- platform API files such as `api.js`, `user.js`, `menu.js`, `authority.js`, `casbin.js`, `system.js`, dictionary APIs, file upload APIs, and system tool APIs

Do not import or create HRMS business API files such as `hr.js`, `attendance.js`, `payroll.js`, `country.js`, or `currency.js` unless a platform feature explicitly requires them.

## Verification Contract

Before considering the technical stack upgrade complete:

- Backend compiles.
- Frontend builds.
- Login works.
- Dynamic menu loading works.
- Platform menus point to existing Vue 3 pages.
- API and button permissions work.
- CRUD flows for user, role, menu, API, dictionary, and platform settings return expected GVA response shape.
- No HRMS business route, menu, model, or frontend page is required for a clean build.

