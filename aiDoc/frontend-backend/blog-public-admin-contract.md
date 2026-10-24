# Blog Public and Admin API Contract

## Transport envelope

Every Blog endpoint returns the common envelope:

```json
{
  "code": 0,
  "data": {},
  "msg": "获取成功"
}
```

All paginated responses have `data.list`, `data.total`, `data.page`, and
`data.pageSize`. Public article lists are ordered by newest `publishedAt`; case
lists are ordered by their configured `sortOrder`, then published content
ordering. Only published and non-deleted records are visible to anonymous
callers.

## Anonymous public API

These are the complete anonymous endpoints. They require no token and have no
write, upload, preview, or admin equivalents under `/public`.

| Method | Path | Response data allowlist |
| --- | --- | --- |
| `GET` | `/public/site-profile` | `brandName`, `roleDescription`, `heroTitle`, `heroSummary`, `avatarUrl`, `brandLogoUrl`, `capabilities`, `biography`, `professionalFocus`, `collaborationApproach`, `contactChannels` |
| `GET` | `/public/articles` | paginated article summaries: `title`, `slug`, `summary`, `coverImageUrl`, `publishedAt`, `featured` |
| `GET` | `/public/articles/:slug` | article summary fields plus `contentMarkdown`, `seoDescription` |
| `GET` | `/public/cases` | paginated case summaries: `title`, `slug`, `scenario`, `resultSummary`, `coverImageUrl`, `featured` |
| `GET` | `/public/cases/:slug` | case summary fields plus `painPoints`, `solution`, `technicalImplementation`, `resultMetrics`, `technologyStack`, `publishedAt` |

Public list parameters are `page`, `pageSize`, and optional `featured`. Public
responses never expose database IDs, draft/offline status, creation time, or
update time. Missing, unpublished, offline, soft-deleted, and otherwise
unavailable public detail resources all return exactly:

```json
{"code":7,"data":{},"msg":"内容不存在"}
```

The frontend treats `code === 7 && msg === '内容不存在'` as a public 404 state;
it must not infer or display a draft distinction.

Only channels whose persisted `isPublic` value is true appear in public site
profile data. The public UI consumes only server-controlled persisted media
URLs. Image selection and upload are authenticated-admin operations; anonymous
users cannot upload arbitrary media or use Markdown image syntax.

## Authenticated private API

All endpoints below are inside the existing JWT and Casbin private group.
Content writes use body-free audit middleware, so Markdown, case details, and
contact values are not recorded in audit request or response bodies.

| Method | Path | Data or payload |
| --- | --- | --- |
| `GET` | `/blog/articles` | paginated `AdminArticle`; query `page`, `pageSize`, optional `status` |
| `POST` | `/blog/articles` | `SaveArticlePayload` → `AdminArticle` |
| `GET` | `/blog/articles/:id` | `AdminArticle` |
| `PUT` | `/blog/articles/:id` | `SaveArticlePayload` → `AdminArticle` |
| `DELETE` | `/blog/articles/:id` | message envelope |
| `POST` | `/blog/articles/:id/publish` | optional `PublishPayload` → message envelope |
| `POST` | `/blog/articles/:id/offline` | message envelope |
| `GET` | `/blog/cases` | paginated `AdminCaseStudy`; query `page`, `pageSize`, optional `status` |
| `POST` | `/blog/cases` | `SaveCaseStudyPayload` → `AdminCaseStudy` |
| `GET` | `/blog/cases/:id` | `AdminCaseStudy` |
| `PUT` | `/blog/cases/:id` | `SaveCaseStudyPayload` → `AdminCaseStudy` |
| `DELETE` | `/blog/cases/:id` | message envelope |
| `POST` | `/blog/cases/:id/publish` | optional `PublishPayload` → message envelope |
| `POST` | `/blog/cases/:id/offline` | message envelope |
| `GET` | `/blog/site-profile` | `AdminSiteProfile` |
| `PUT` | `/blog/site-profile` | `SaveSiteProfilePayload` → `AdminSiteProfile` |

`SaveArticlePayload` contains `title`, `slug`, `summary`, `contentMarkdown`,
`coverImageUrl`, `seoDescription`, and `featured`. `SaveCaseStudyPayload`
contains `title`, `slug`, `scenario`, `resultSummary`, `painPoints`, `solution`,
`technicalImplementation`, `resultMetrics`, `technologyStack`, `coverImageUrl`,
`sortOrder`, and `featured`. `SaveSiteProfilePayload` contains every public
profile field plus channel `isPublic` flags. `PublishPayload` optionally carries
`publishedAt` as an ISO-8601 timestamp.

Admin resources additionally expose `id`, timestamps, statuses, and case
`sortOrder`. IDs are path-controlled for updates; creation requests must not
send one.

## Markdown rendering boundary

`web/src/utils/blogMarkdown.ts` owns the sole trusted Markdown rendering path.
It parses content with Marked and highlight.js, generates all heading IDs,
collects only H2/H3 table-of-contents entries, then sanitizes output through a
strict DOMPurify allowlist. It excludes images, SVG, forms, embeds, event
handlers, styles, and unsafe URI schemes. Only `https:` anchors receive
`target="_blank" rel="noopener noreferrer"`; mail, same-origin, and fragment
links stay in the current tab.

Future `v-html` usage is limited to `MarkdownArticle.vue` rendering the helper
output. Admin previews must use the same renderer and never insert raw Markdown
HTML.

## Release order

Release in this sequence: backend migration and scoped provisioning, API
verification, then frontend rollout. Deploying frontend routes or admin
metadata before Blog tables and private policies exist is unsupported.
