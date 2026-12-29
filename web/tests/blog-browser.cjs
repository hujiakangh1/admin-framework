// Optional browser acceptance: build first, then run with Playwright available.
// BLOG_PLAYWRIGHT can point to an existing Playwright installation.
/* global require, process, __dirname */
const { chromium } = require(process.env.BLOG_PLAYWRIGHT || 'playwright')
const assert = require('node:assert/strict')
const http = require('node:http')
const fs = require('node:fs')
const path = require('node:path')
const { Buffer } = require('node:buffer')

const root = path.resolve(__dirname, '../dist')
// The server fills in this part on article and case pages, so the build must
// keep it, with a full address for the share image.
assert.match(
  fs.readFileSync(path.join(root, 'index.html'), 'utf8'),
  /<!-- page-meta:start -->[^]*<title>[^]*content="https?:\/\/[^"%]+\/share-cover\.png"[^]*<!-- page-meta:end -->/
)
const now = '2026-10-21T12:00:00Z'
const article = {
  id: 1,
  title: 'BOS 插件工程实践',
  slug: 'bos-guide',
  summary: '一篇用于验收的合成技术文章。',
  contentMarkdown:
    '# 工程实践\n\n## 实现步骤\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```go\nfmt.Println("ok")\n```\n\n<script>window.__blogUnsafe = true</script><img src=x onerror="window.__blogUnsafe = true">\n\n[安全链接](https://example.test)',
  seoDescription: '合成搜索描述。',
  coverImageUrl: '',
  featured: true,
  publishedAt: now,
  status: 'published',
  createdAt: now,
  updatedAt: now
}
const caseStudy = {
  id: 1,
  title: 'ERP 接口集成实践',
  slug: 'erp-integration',
  scenario: '通用业务场景',
  resultSummary: '合成验收案例，不代表实际客户成果。',
  painPoints: '数据重复录入。',
  solution: '通过接口连接业务流程。',
  technicalImplementation: 'Go / BOS',
  resultMetrics: '验证系统协作链路。',
  technologyStack: ['Go', 'BOS'],
  sortOrder: 0,
  coverImageUrl: '',
  featured: true,
  publishedAt: now,
  status: 'published',
  createdAt: now,
  updatedAt: now
}
const profile = {
  id: 1,
  brandName: '工程手记',
  roleDescription: '金蝶云星空 ERP 工程师',
  heroTitle: '让业务与系统，协同向前。',
  heroSummary: 'ERP 二次开发、系统集成与流程优化的工程笔记。',
  avatarUrl: '',
  brandLogoUrl: '',
  capabilities: ['BOS 二次开发', 'ERP 系统集成', '流程自动化', '全栈工程'],
  biography: '合成验收资料。',
  professionalFocus: '系统集成与业务协作。',
  collaborationApproach: '从业务问题开始。',
  certifications: [
    ...Array.from({ length: 6 }, (_, index) => ({
      name: `合成认证 ${index + 1}`,
      issuer: '合成发证机构',
      issuedOn: '',
      expiresOn: index === 2 ? '2000-01-01' : '',
      imageUrl:
        index === 0
          ? 'https://media.example.test/certificate.png'
          : index === 1
          ? 'https://media.example.test/missing.png'
          : '',
      verificationUrl: 'https://example.test/certificate',
      sortOrder: 5 - index,
      isPublic: true,
      featured: index < 5
    })),
    {
      name: '私有合成认证',
      issuer: '私有机构',
      issuedOn: '',
      expiresOn: '',
      imageUrl: '',
      verificationUrl: 'https://private.example.test/certificate',
      sortOrder: -100,
      isPublic: false,
      featured: true
    }
  ],
  contactChannels: [
    {
      kind: 'email',
      label: '公开邮箱',
      value: 'public@example.test',
      isPublic: true
    },
    {
      kind: 'email',
      label: '私密邮箱',
      value: 'private@example.test',
      isPublic: false
    }
  ],
  createdAt: now,
  updatedAt: now
}
const articles = [article]
const cases = [caseStudy]
const calls = []
const visits = []
let failArticleFeed = false
let failProfile = false
let legacyProfile = false
const menus = [
  {
    ID: 1,
    path: 'brand-site',
    name: 'brandSite',
    component: 'view/routerHolder.vue',
    meta: { title: '个人品牌站', icon: 'document' },
    children: [
      {
        ID: 2,
        path: 'articles',
        name: 'blogArticle',
        component: 'view/blog/articles/index.vue',
        meta: { title: '文章管理', icon: 'reading' }
      },
      {
        ID: 3,
        path: 'cases',
        name: 'blogCase',
        component: 'view/blog/cases/index.vue',
        meta: { title: '案例管理', icon: 'briefcase' }
      },
      {
        ID: 4,
        path: 'profile',
        name: 'blogProfile',
        component: 'view/blog/profile/index.vue',
        meta: { title: '站点资料', icon: 'user' }
      },
      {
        ID: 5,
        path: 'visits',
        name: 'blogVisit',
        component: 'view/blog/visits/index.vue',
        meta: { title: '访客记录', icon: 'data-analysis' }
      }
    ]
  }
]

async function mock(route) {
  const request = route.request()
  const url = new URL(request.url())
  const endpoint = url.pathname.replace(/^\/api(?=\/)/, '')
  if (url.hostname === 'media.example.test') {
    if (url.pathname.includes('missing')) return route.abort('failed')
    return route.fulfill({
      contentType: 'image/png',
      body: Buffer.from(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/Z5sAAAAASUVORK5CYII=',
        'base64'
      )
    })
  }
  if (!/^\/(public|blog|user|menu|base|sysParams)\//.test(endpoint)) {
    if (url.pathname.startsWith('/api/'))
      return route.fulfill({ json: { code: 0, data: {}, msg: '成功' } })
    return route.continue()
  }
  calls.push({
    endpoint,
    method: request.method(),
    token: request.headers()['x-token']
  })
  const respond = (data = {}, code = 0, msg = '成功') =>
    route.fulfill({ json: { code, data, msg } })
  if (endpoint.startsWith('/public/'))
    assert.equal(
      request.headers()['x-token'],
      undefined,
      'Public transport must not send admin tokens'
    )
  if (endpoint === '/user/getUserInfo')
    return respond({
      userInfo: {
        ID: 1,
        uuid: '00000000-0000-0000-0000-000000000001',
        nickName: '验收管理员',
        headerImg: '',
        authorityId: 888,
        authority: {
          authorityId: 888,
          authorityName: '管理员',
          defaultRouter: 'blogArticle'
        },
        authorities: []
      }
    })
  if (endpoint === '/menu/getMenu') return respond({ menus })
  if (endpoint === '/base/captcha')
    return respond({
      captchaId: 'test',
      picPath: '',
      captchaLength: 4,
      openCaptcha: false
    })
  if (endpoint === '/public/visits') {
    visits.push(request.postDataJSON())
    return respond()
  }
  if (endpoint === '/blog/visits/summary') {
    const count = { visitors: 1, views: visits.length }
    return respond({
      today: count,
      last7Days: count,
      last30Days: count,
      popular: []
    })
  }
  if (endpoint === '/blog/visitor-links') return respond({ list: [] })
  if (endpoint === '/blog/visits')
    return respond({
      list: [
        {
          id: 1,
          startedAt: now,
          lastSeenAt: now,
          source: '直接打开',
          linkId: 0,
          linkName: '',
          region: '上海',
          ip: '203.0.113.1',
          device: 'Windows',
          browser: 'Edge',
          pages: visits.map(({ path }) => ({
            path,
            title: path,
            viewedAt: now
          }))
        }
      ],
      total: 1,
      page: 1,
      pageSize: 10
    })
  if (endpoint === '/public/site-profile') {
    if (failProfile) return route.abort('failed')
    return respond({
      ...profile,
      certifications: legacyProfile
        ? undefined
        : profile.certifications
            .filter((item) => item.isPublic)
            .map((item) => {
              const publicItem = { ...item }
              delete publicItem.isPublic
              return publicItem
            }),
      contactChannels: profile.contactChannels.filter((c) => c.isPublic)
    })
  }
  if (endpoint === '/blog/site-profile') {
    if (request.method() === 'PUT')
      Object.assign(profile, request.postDataJSON())
    return respond(profile)
  }
  const match = endpoint.match(
    /^\/(public|blog)\/(articles|cases)(?:\/([^/]+))?(?:\/(publish|offline))?$/
  )
  if (!match) return respond()
  const [, boundary, type, key, action] = match
  const collection = type === 'articles' ? articles : cases
  if (boundary === 'public') {
    if (type === 'articles' && !key && failArticleFeed)
      return route.abort('failed')
    if (key) {
      const item = collection.find(
        (row) => row.slug === key && row.status === 'published'
      )
      return item ? respond(item) : respond({}, 7, '内容不存在')
    }
    const list = collection.filter(
      (row) =>
        row.status === 'published' &&
        (url.searchParams.get('featured') !== 'true' || row.featured)
    )
    const pageNumber = Number(url.searchParams.get('page')) || 1
    const pageSize = Number(url.searchParams.get('pageSize')) || 10
    return respond({
      list: list.slice((pageNumber - 1) * pageSize, pageNumber * pageSize),
      total: list.length,
      page: pageNumber,
      pageSize
    })
  }
  assert.equal(request.headers()['x-token'], 'blog-browser-test-token')
  if (!key && request.method() === 'GET')
    return respond({
      list: collection.filter(
        (row) =>
          !url.searchParams.get('status') ||
          row.status === url.searchParams.get('status')
      ),
      total: collection.length,
      page: 1,
      pageSize: 10
    })
  if (!key && request.method() === 'POST') {
    const input = request.postDataJSON()
    assert.equal(input.status, undefined, 'Saving must not publish')
    const row = {
      ...input,
      id: collection.length + 1,
      status: 'draft',
      publishedAt: null,
      createdAt: now,
      updatedAt: now
    }
    collection.push(row)
    return respond(row)
  }
  const row = collection.find((item) => item.id === Number(key))
  if (!row) return respond({}, 7, '内容不存在')
  if (action === 'publish') {
    row.status = 'published'
    row.publishedAt = now
    return respond()
  }
  if (action === 'offline') {
    row.status = 'draft'
    return respond()
  }
  if (request.method() === 'PUT') Object.assign(row, request.postDataJSON())
  if (request.method() === 'DELETE')
    collection.splice(collection.indexOf(row), 1)
  return respond(row)
}

async function main() {
  const server = http.createServer((req, res) => {
    const pathname = decodeURIComponent(
      new URL(req.url, 'http://local.test').pathname
    )
    let filename = path.resolve(root, '.' + pathname)
    if (
      !filename.startsWith(root + path.sep) ||
      !fs.existsSync(filename) ||
      fs.statSync(filename).isDirectory()
    )
      filename = path.join(root, 'index.html')
    const types = {
      '.js': 'text/javascript',
      '.css': 'text/css',
      '.html': 'text/html',
      '.svg': 'image/svg+xml',
      '.png': 'image/png',
      '.woff2': 'font/woff2'
    }
    res.setHeader(
      'Content-Type',
      types[path.extname(filename)] || 'application/octet-stream'
    )
    fs.createReadStream(filename).pipe(res)
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const base = `http://127.0.0.1:${server.address().port}`
  const browser = await chromium.launch({
    headless: true,
    ...(process.env.BLOG_BROWSER_EXECUTABLE
      ? { executablePath: process.env.BLOG_BROWSER_EXECUTABLE }
      : {})
  })
  const context = await browser.newContext({
    viewport: { width: 1440, height: 1000 }
  })
  await context.route('**/*', mock)
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  const scripts = []
  page.on('request', (request) => scripts.push(request.url()))
  const description = () =>
    page.locator('meta[name="description"]').getAttribute('content')
  try {
    await page.goto(base)
    await page.getByRole('heading', { name: profile.heroTitle }).waitFor()
    await page.getByRole('heading', { name: caseStudy.title }).waitFor()
    assert.equal(
      scripts.some((url) => /vendor-markdown.*\.js$/.test(url)),
      false,
      'Home must not download the article renderer'
    )
    const siteDescription = await description()
    assert.ok(siteDescription)
    await page
      .getByRole('navigation')
      .getByRole('link', { name: '认证资质', exact: true })
      .waitFor({ timeout: 5000 })
    assert.equal(await page.locator('.certification-card').count(), 4)
    assert.equal(
      await page.getByText('私有合成认证', { exact: true }).count(),
      0
    )
    assert.deepEqual(
      await page.locator('.certification-card h3').allTextContents(),
      ['合成认证 5', '合成认证 4', '合成认证 3', '合成认证 2']
    )
    await page
      .getByRole('navigation')
      .getByRole('link', { name: '认证资质', exact: true })
      .click()
    await page.getByRole('heading', { name: '认证资质', exact: true }).waitFor()
    await page.locator('.certification-card').nth(5).waitFor()
    assert.equal(await page.locator('.certification-card').count(), 6)
    await page.getByText('证书图片暂时无法加载', { exact: true }).waitFor()
    assert.equal(await page.getByText('已过期', { exact: true }).count(), 1)
    await page
      .getByRole('button', { name: '预览合成认证 1证书', exact: true })
      .click()
    await page
      .getByRole('dialog', { name: '合成认证 1证书预览', exact: true })
      .waitFor()
    await page.keyboard.press('Escape')
    await page.getByRole('dialog').waitFor({ state: 'hidden' })
    assert.equal(
      await page
        .getByRole('button', { name: '预览合成认证 1证书', exact: true })
        .evaluate((el) => el === document.activeElement),
      true
    )
    await page.setViewportSize({ width: 375, height: 812 })
    assert.equal(
      await page
        .locator('.public-portal')
        .evaluate((el) => el.scrollWidth <= window.innerWidth),
      true
    )
    if (process.env.BLOG_SCREENSHOT_DIR)
      await page.screenshot({
        path: path.join(
          process.env.BLOG_SCREENSHOT_DIR,
          'certifications-mobile.png'
        ),
        fullPage: true
      })
    await page.setViewportSize({ width: 1440, height: 1000 })
    if (process.env.BLOG_SCREENSHOT_DIR)
      await page.screenshot({
        path: path.join(
          process.env.BLOG_SCREENSHOT_DIR,
          'certifications-desktop.png'
        ),
        fullPage: true
      })
    await page.goto(base + '/about')
    await page
      .locator('main')
      .getByRole('link', { name: '查看全部认证', exact: false })
      .waitFor()
    failProfile = true
    await page.goto(base + '/certifications')
    await page.getByRole('button', { name: '重新加载' }).waitFor()
    failProfile = false
    await page.getByRole('button', { name: '重新加载' }).click()
    await page.locator('.certification-card').nth(5).waitFor()
    legacyProfile = true
    await page.reload()
    await page.getByRole('heading', { name: '认证资料正在整理中' }).waitFor()
    legacyProfile = false
    await page.goto(base)
    await page.getByRole('heading', { name: profile.heroTitle }).waitFor()
    assert.equal(
      calls.some(
        (c) =>
          c.endpoint.startsWith('/user/') || c.endpoint.startsWith('/menu/')
      ),
      false
    )
    assert.equal(await page.getByText('private@example.test').count(), 0)
    assert.equal(await page.locator('.cover-placeholder').count(), 2)
    if (process.env.BLOG_SCREENSHOT_DIR)
      await page.screenshot({
        path: path.join(process.env.BLOG_SCREENSHOT_DIR, 'blog-desktop.png'),
        fullPage: true
      })
    await page.setViewportSize({ width: 375, height: 812 })
    const menu = page.locator('.mobile-toggle')
    await menu.click()
    assert.equal(await menu.getAttribute('aria-expanded'), 'true')
    await page
      .getByRole('navigation')
      .getByRole('link', { name: '技术文章' })
      .click()
    await page.getByRole('heading', { name: '技术文章', exact: true }).waitFor()
    assert.equal(
      await page.evaluate(
        () =>
          document.querySelector('.public-portal').scrollWidth <=
          window.innerWidth
      ),
      true
    )
    if (process.env.BLOG_SCREENSHOT_DIR)
      await page.screenshot({
        path: path.join(process.env.BLOG_SCREENSHOT_DIR, 'blog-mobile.png'),
        fullPage: true
      })
    await page.goto(base + '/articles/bos-guide')
    await page.getByRole('heading', { name: article.title }).waitFor()
    assert.equal(await page.locator('.markdown-article table').count(), 1)
    assert.equal(await page.locator('.article-toc a').count(), 1)
    assert.equal(
      await page
        .locator('.markdown-article img,.markdown-article script')
        .count(),
      0
    )
    assert.equal(await page.evaluate(() => window.__blogUnsafe), undefined)
    assert.equal(await description(), article.seoDescription)

    // Returning from an article keeps the loaded list, search and position.
    articles.push(
      ...Array.from({ length: 23 }, (_, index) => ({
        ...article,
        id: 100 + index,
        title: `合成列表文章 ${index + 1}`,
        slug: `filler-${index + 1}`,
        featured: false
      }))
    )
    await page.setViewportSize({ width: 1440, height: 1000 })
    await page.goto(base + '/articles')
    const cards = page.locator('.public-card')
    const scrollTop = () =>
      page.locator('.public-portal').evaluate((el) => el.scrollTop)
    await page.getByRole('button', { name: '加载更多文章' }).click()
    await cards.nth(23).waitFor()
    await page.getByPlaceholder('搜索已加载文章的标题或摘要').fill('合成')
    const target = page.locator('a[href="/articles/filler-20"]')
    await target.scrollIntoViewIfNeeded()
    const listPosition = await scrollTop()
    assert.ok(listPosition > 500)
    await target.click()
    await page.locator('.article-toc').waitFor()
    assert.equal(await scrollTop(), 0)
    await page.locator('.article-toc a').first().click()
    await page.waitForURL(/\/articles\/filler-20#./)
    await page.getByRole('link', { name: '返回技术文章' }).click()
    await page.waitForURL(base + '/articles')
    await cards.nth(23).waitFor()
    assert.equal(await cards.count(), 24)
    assert.equal(
      await page.getByPlaceholder('搜索已加载文章的标题或摘要').inputValue(),
      '合成'
    )
    assert.equal(await scrollTop(), listPosition)
    assert.equal(await description(), siteDescription)
    await page.goForward()
    await page.locator('.article-toc').waitFor()
    await page
      .getByRole('navigation')
      .getByRole('link', { name: '技术文章' })
      .click()
    await cards.nth(11).waitFor()
    assert.equal(await cards.count(), 12, 'Opening from the menu starts over')
    assert.equal(await scrollTop(), 0)
    await page.goto(base + '/articles/filler-1')
    await page.getByRole('link', { name: '返回技术文章' }).click()
    await page.waitForURL(base + '/articles')
    articles.length = 1
    await page.goto(base + '/articles/missing')
    await page.getByRole('heading', { name: '这一页，暂未写下。' }).waitFor()
    failArticleFeed = true
    await page.goto(base + '/articles')
    await page.getByRole('button', { name: '重新加载' }).waitFor()
    failArticleFeed = false
    await page.getByRole('button', { name: '重新加载' }).click()
    await page.getByRole('heading', { name: article.title }).waitFor()
    await page.goto(base + '/admin')
    await page.waitForURL(/\/login\?redirect=/)
    assert.equal(visits[0].path, '/')
    assert.ok(visits.some((visit) => visit.path === '/articles/missing'))
    assert.equal(new Set(visits.map((visit) => visit.visitorId)).size, 1)
    assert.ok(
      visits.every((visit) => !/^\/(admin|login|layout)/.test(visit.path)),
      'Only public pages are reported'
    )
    const anonymousVisits = visits.length
    await page.evaluate(() =>
      localStorage.setItem('token', 'blog-browser-test-token')
    )
    await page.setViewportSize({ width: 1440, height: 1000 })
    await page.goto(base + '/admin')
    await page.getByRole('heading', { name: '文章管理', exact: true }).waitFor()
    await page.getByRole('button', { name: '新建文章', exact: true }).click()
    let dialog = page.locator('.el-dialog:visible')
    await dialog.getByLabel('文章标题').fill('浏览器验收草稿')
    // Closing by accident keeps the text; a reload offers it again.
    const box = page.locator('.el-message-box:visible')
    await page.keyboard.press('Escape')
    await box.getByRole('button', { name: '继续编辑', exact: true }).click()
    await box.waitFor({ state: 'hidden' })
    assert.equal(
      await dialog.getByLabel('文章标题').inputValue(),
      '浏览器验收草稿'
    )
    await dialog.getByText('未保存，已暂存在本机').waitFor()
    await page.reload()
    await page.getByRole('button', { name: '新建文章', exact: true }).click()
    await box.getByRole('button', { name: '恢复草稿', exact: true }).click()
    await box.waitFor({ state: 'hidden' })
    assert.equal(
      await dialog.getByLabel('文章标题').inputValue(),
      '浏览器验收草稿'
    )
    await dialog.getByLabel('Slug（公开链接标识）').fill('browser-draft')
    await dialog.getByLabel('摘要', { exact: true }).fill('合成验收摘要')
    await dialog
      .getByPlaceholder('标题、摘要和正文在发布前必填。')
      .fill('## 浏览器验收\n\n正文。')
    await dialog.getByRole('tab', { name: '安全预览' }).click()
    await dialog
      .getByRole('heading', { name: '浏览器验收', exact: true })
      .waitFor()
    await dialog.getByRole('button', { name: '保存草稿', exact: true }).click()
    const draftRow = page
      .locator('.el-table__row')
      .filter({ hasText: '浏览器验收草稿' })
    await draftRow.waitFor()
    const localDrafts = () =>
      page.evaluate(() =>
        Object.keys(localStorage).filter((key) => key.startsWith('blog-draft:'))
      )
    assert.deepEqual(await localDrafts(), [], 'Saving removes the local draft')
    await page.getByRole('button', { name: '新建文章', exact: true }).click()
    await dialog.getByLabel('文章标题').fill('不要的内容')
    await dialog.getByRole('button', { name: '取消', exact: true }).click()
    await box.getByRole('button', { name: '放弃修改', exact: true }).click()
    await dialog.waitFor({ state: 'hidden' })
    assert.deepEqual(await localDrafts(), [])
    await page.getByRole('button', { name: '新建文章', exact: true }).click()
    assert.equal(await dialog.getByLabel('文章标题').inputValue(), '')
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'hidden' })
    assert.equal(await box.count(), 0, 'Unchanged editors close directly')
    assert.equal(
      articles.find((a) => a.slug === 'browser-draft').status,
      'draft'
    )
    await draftRow.getByRole('button', { name: '发布', exact: true }).click()
    await page
      .locator('.el-dialog:visible')
      .getByRole('button', { name: '确认发布', exact: true })
      .click()
    await draftRow.getByRole('button', { name: '下线', exact: true }).waitFor()
    await draftRow.getByRole('button', { name: '下线', exact: true }).click()
    await page.getByRole('button', { name: '确定', exact: true }).click()
    await draftRow.getByRole('button', { name: '发布', exact: true }).waitFor()
    assert.equal(
      articles.find((a) => a.slug === 'browser-draft').status,
      'draft'
    )
    await page.goto(base + '/layout/brand-site/cases')
    await page.getByRole('heading', { name: '案例管理', exact: true }).waitFor()
    await page.getByRole('button', { name: '新建案例', exact: true }).click()
    dialog = page.locator('.el-dialog:visible')
    await dialog.getByLabel('案例标题').fill('合成案例草稿')
    await dialog.getByLabel('Slug（公开链接标识）').fill('browser-case')
    await dialog.getByLabel('行业 / 场景').fill('验收场景')
    for (const label of ['背景与痛点', '解决方案', '成果指标'])
      await dialog.getByLabel(label, { exact: true }).fill('合成验收内容。')
    await dialog.getByRole('button', { name: '保存草稿', exact: true }).click()
    await page
      .locator('.el-table__row')
      .filter({ hasText: '合成案例草稿' })
      .waitFor()
    await page.goto(base + '/layout/brand-site/profile')
    await page.getByRole('heading', { name: '站点资料', exact: true }).waitFor()
    await page
      .getByRole('button', { name: '预览公开联系方式', exact: true })
      .click()
    const preview = page.locator('.blog-contact-preview')
    assert.equal(await preview.getByText('public@example.test').count(), 1)
    assert.equal(await preview.getByText('private@example.test').count(), 0)
    await page
      .getByRole('button', { name: '预览公开认证', exact: true })
      .click()
    const certPreview = page.locator('.blog-certification-preview')
    await certPreview.locator('.certification-card').nth(5).waitFor()
    assert.equal(await certPreview.getByText('私有合成认证').count(), 0)
    await page.getByRole('button', { name: '添加认证', exact: true }).click()
    const newCert = page.locator('.certification-editor-item').last()
    await newCert
      .getByLabel('认证名称', { exact: true })
      .fill('合成财务实施认证')
    await newCert.getByLabel('发证机构', { exact: true }).fill('合成机构')
    await newCert
      .getByLabel('验证链接（HTTPS）', { exact: true })
      .fill('https://example.test/finance-certificate')
    assert.equal(
      await newCert
        .getByRole('checkbox', { name: '允许在公开网站展示', exact: true })
        .isChecked(),
      false
    )
    await newCert
      .locator('label.el-checkbox')
      .filter({ hasText: '首页精选认证' })
      .click()
    assert.equal(
      await certPreview.getByText('合成财务实施认证', { exact: true }).count(),
      0
    )
    await newCert
      .locator('label.el-checkbox')
      .filter({ hasText: '允许在公开网站展示' })
      .click()
    await certPreview
      .getByRole('heading', { name: '合成财务实施认证', exact: true })
      .waitFor()
    await page
      .getByRole('button', { name: '保存站点资料', exact: true })
      .click()
    await page.getByText('站点资料已保存', { exact: true }).waitFor()
    await page.reload()
    await page
      .locator('.certification-editor-item')
      .last()
      .getByLabel('认证名称', { exact: true })
      .waitFor()
    assert.equal(
      await page
        .locator('.certification-editor-item')
        .last()
        .getByLabel('认证名称', { exact: true })
        .inputValue(),
      '合成财务实施认证'
    )
    await page.goto(base + '/certifications')
    await page
      .getByRole('heading', { name: '合成财务实施认证', exact: true })
      .waitFor()
    assert.equal(
      visits.length,
      anonymousVisits,
      'A browser signed in to the admin must not be reported'
    )
    await page.goto(base + '/layout/brand-site/visits')
    await page.getByRole('heading', { name: '访客记录', exact: true }).waitFor()
    await page
      .locator('.el-table__row')
      .filter({ hasText: '上海' })
      .getByText(`共 ${anonymousVisits} 页`)
      .waitFor()
    await page.goto(base + '/layout/no-such-page')
    await page.getByText('页面被神秘力量吸走了', { exact: true }).waitFor()
    assert.equal(new URL(page.url()).pathname, '/layout/404')
    assert.deepEqual(errors, [])
    console.log(
      'PASS: public desktop/mobile, no anonymous admin bootstrap, missing/error/retry, safe Markdown, editors, contact privacy, certification filtering/preview/expiry/legacy/retry/admin save, return to list, local drafts, visit reports and records.'
    )
  } catch (error) {
    if (process.env.BLOG_SCREENSHOT_DIR)
      await page
        .screenshot({
          path: path.join(process.env.BLOG_SCREENSHOT_DIR, 'blog-failure.png'),
          fullPage: true
        })
        .catch(() => {})
    if (errors.length) console.error('Browser errors:', errors)
    throw error
  } finally {
    await context.close()
    await browser.close()
    await new Promise((resolve) => server.close(resolve))
  }
}
main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
