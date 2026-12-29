# Third-Party Notices

This product includes software derived from the gin-vue-admin project by flipped-aurora.

- Upstream project: https://github.com/flipped-aurora/gin-vue-admin
- Upstream license: Apache License 2.0
- Local license copy: `LICENSE`

The Apache License 2.0 permits commercial use, modification, distribution, and private use, subject to its conditions. Keep the upstream copyright, license, patent, and notice information with any redistributed copies.

This project has been adapted as a development framework under the project name `gva-framework-admin`. The renamed project is not endorsed by, affiliated with, or sponsored by the original gin-vue-admin authors unless separately stated.

## Build Tool Modifications (2026-10-17)

The following third-party build-time dependencies have been removed and replaced:

- `vite-auto-import-svg@2.6.0` (ISC license) — removed. Its `generateBundle` step injected an unremovable copyright/authorization banner into production bundles. Replaced by the local Vite plugin `web/vitePlugin/svg.js` (plugin name `local-svg-sprite`), which builds an inline SVG `<symbol>` sprite from `web/src/assets/icons/` and `web/src/plugin/` and injects it into `index.html`. The local implementation is written for this project and is not derived from the removed package's source code; the symbol ID naming convention (`<plugin>-<filename>`) follows this project's own `web/src/core/global.js`, which originates from the Apache-2.0 upstream.
- `vite-check-multiple-dom@0.2.1` (MIT license) — removed, together with its client-side runtime (`setupVueRootValidator` in `web/src/main.js`). Its `closeBundle` hook was coupled to the SVG plugin above and would blank the built `index.html` when that plugin was absent.
- `web/vitePlugin/secret/index.js` (local helper that fed placeholder license keys to the SVG plugin) — deleted.

Neither removed package's code is bundled in, or distributed with, this project's build output. Their license notices are recorded here for attribution of the prior dependency history. All other notices and license terms above remain unchanged and in force.

## IP Region Data (2026-12-28)

- `server/resource/ip2region/ip2region_v4.xdb` is the unmodified IPv4 data file of [ip2region](https://github.com/lionsoul2014/ip2region) v3.18.0, dual-licensed under the Apache License 2.0 and the MIT License. It is redistributed here under the Apache License 2.0. The backend reads it with the project's Go binding, `github.com/lionsoul2014/ip2region/binding/golang`, under the same license.
