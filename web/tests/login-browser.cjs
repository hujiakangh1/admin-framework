// Optional browser acceptance for the login page: build first, then run with
// Playwright available. LOGIN_PLAYWRIGHT can point to an existing installation,
// LOGIN_SCREENSHOT_DIR keeps screenshots.
/* global require, process, __dirname */
const { chromium } = require(process.env.LOGIN_PLAYWRIGHT || 'playwright')
const assert = require('node:assert/strict')
const http = require('node:http')
const fs = require('node:fs')
const path = require('node:path')
const { Buffer } = require('node:buffer')

const root = path.resolve(__dirname, '../dist')
// A host name, not an IP: behind nginx the server then sets a domain cookie.
const HOST = 'admin.example.test'
const TYPES = {
  '.html': 'text/html',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.png': 'image/png',
  '.svg': 'image/svg+xml'
}
const picPath =
  'data:image/svg+xml;base64,' +
  Buffer.from(
    '<svg xmlns="http://www.w3.org/2000/svg" width="240" height="80"><text x="20" y="56" font-size="46">482913</text></svg>'
  ).toString('base64')

const state = { captchas: 0, defaultRouter: 'dashboard', menuStatus: 200 }
const user = () => ({
  ID: 1,
  uuid: 'u',
  nickName: 'n',
  headerImg: '',
  authority: { defaultRouter: state.defaultRouter }
})

function api(endpoint, response) {
  const send = (data, code = 0, msg = '', status = 200) => {
    response.writeHead(status, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify({ code, data, msg }))
  }
  if (endpoint === '/base/captcha') {
    state.captchas++
    return send({
      captchaId: 'c',
      picPath,
      captchaLength: 6,
      openCaptcha: true
    })
  }
  if (endpoint === '/base/login') {
    response.setHeader('Set-Cookie', `x-token=issued; Path=/; Domain=${HOST}`)
    return send({ token: 'issued', user: user() })
  }
  if (endpoint === '/user/getUserInfo') return send({ userInfo: user() })
  if (endpoint === '/menu/getMenu')
    return state.menuStatus === 200
      ? send({ menus: [] })
      : send({}, 7, 'boom', state.menuStatus)
  return send({})
}

const server = http.createServer((request, response) => {
  const { pathname } = new URL(request.url, 'http://localhost')
  if (pathname.startsWith('/api/')) return api(pathname.slice(4), response)
  const file = path.join(root, path.normalize(pathname))
  const found = path.extname(file) && fs.existsSync(file)
  const target = found ? file : path.join(root, 'index.html')
  response.writeHead(200, {
    'Content-Type': TYPES[path.extname(target)] || 'application/octet-stream'
  })
  fs.createReadStream(target).pipe(response)
})

const card = (page) => page.locator('.auth-card').waitFor()
const notice = (page) => page.locator('.notice-title').innerText()
async function signIn(page) {
  await page.fill('[name=username]', 'admin')
  await page.fill('[name=password]', 'secret1')
  await page.fill('[name=captcha]', '482913')
  await page.keyboard.press('Enter')
}
// A person holds the button for a moment, long enough for the page to move.
async function clickTopEdge(page, selector) {
  const box = await page.locator(selector).boundingBox()
  await page.mouse.move(box.x + box.width / 2, box.y + 3)
  await page.mouse.down()
  await page.waitForTimeout(120)
  await page.mouse.up()
  await page.waitForTimeout(300)
}

const checks = {
  async 'short windows can scroll to the login button'(open) {
    for (const [width, height] of [
      [1280, 600],
      [844, 390]
    ]) {
      const page = await open('/login', { width, height })
      await page.keyboard.press('Enter')
      await page.locator('.el-form-item__error').nth(2).waitFor()
      // Over the brand side, where a wheel must work as well.
      await page.mouse.move(width * 0.1, height / 2)
      await page.mouse.wheel(0, 1000)
      await page.waitForTimeout(200)
      const seen = await page.evaluate(() => {
        // Allow 1px: scroll offsets are rounded.
        const box = (s) => document.querySelector(s).getBoundingClientRect()
        return {
          button: box('.submit-btn').bottom <= innerHeight,
          footer: box('.page-footer').bottom <= innerHeight + 1,
          brand:
            innerHeight < 600 ||
            box('.brand-panel').bottom >= innerHeight - 1
        }
      })
      await shoot(page, `short-${width}x${height}`)
      assert.deepEqual(seen, { button: true, footer: true, brand: true })
    }
  },
  async 'phones have no sideways scrolling'(open) {
    const page = await open('/login', { width: 375, height: 667 })
    await shoot(page, 'phone')
    assert.ok(
      await page.evaluate(
        () => document.querySelector('.login-page').scrollWidth <= 375
      )
    )
  },
  async 'the first click is not lost'(open) {
    let page = await open('/login', { width: 1000, height: 800 })
    await clickTopEdge(page, '.aux-links .text-btn')
    assert.equal(await notice(page), '请联系系统管理员重置密码')
    page = await open('/login', { width: 1000, height: 800 })
    const before = state.captchas
    await clickTopEdge(page, '.captcha-meta .text-btn')
    assert.equal(state.captchas, before + 1)
  },
  async 'switching the language keeps what was typed'(open) {
    const page = await open('/login')
    await page.fill('[name=username]', 'zhangsan')
    await page.click('.page-tools [role=button]')
    await page.getByText('English', { exact: true }).click()
    await page.getByRole('heading', { name: 'Sign in' }).waitFor()
    assert.equal(await page.inputValue('[name=username]'), 'zhangsan')
    assert.equal(await page.evaluate(() => window.localStorage.lang), 'en')
  },
  async 'a failed menu request leaves the login page usable'(open) {
    state.menuStatus = 500
    const page = await open('/login')
    await signIn(page)
    await page.locator('.notice-title').waitFor()
    await shoot(page, 'entry-failed')
    assert.match(await notice(page), /后台页面加载失败/)
    assert.equal(await page.getByText('检测到接口错误').count(), 0)
    await page.reload()
    await card(page)
  },
  async 'a role without a home page can switch accounts'(open) {
    state.defaultRouter = 'missing'
    const page = await open('/admin')
    await signIn(page)
    await page.locator('.notice-title').waitFor()
    assert.match(await notice(page), /没有可用的首页/)
    await page.goto(page.url().replace(/\?.*/, ''))
    await card(page)
  }
}

async function shoot(page, name) {
  if (process.env.LOGIN_SCREENSHOT_DIR)
    await page.screenshot({
      path: path.join(process.env.LOGIN_SCREENSHOT_DIR, `${name}.png`)
    })
}

async function main() {
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const base = `http://${HOST}:${server.address().port}`
  const browser = await chromium.launch({
    executablePath: process.env.LOGIN_BROWSER_EXECUTABLE || undefined,
    args: [`--host-resolver-rules=MAP ${HOST} 127.0.0.1`, '--no-proxy-server']
  })
  let failed = 0
  for (const [name, check] of Object.entries(checks)) {
    Object.assign(state, { defaultRouter: 'dashboard', menuStatus: 200 })
    const contexts = []
    const open = async (url, viewport = { width: 1440, height: 900 }) => {
      const context = await browser.newContext({ viewport })
      contexts.push(context)
      const page = await context.newPage()
      page.setDefaultTimeout(5000)
      await page.goto(base + url)
      await card(page)
      await page.locator('.captcha-image img').waitFor()
      return page
    }
    try {
      await check(open)
      console.log(`PASS: ${name}`)
    } catch (error) {
      failed++
      console.log(`FAIL: ${name}\n  ${error.message.split('\n').slice(0, 12).join('\n  ')}`)
    }
    await Promise.all(contexts.map((context) => context.close()))
  }
  await browser.close()
  server.close()
  process.exitCode = failed ? 1 : 0
}
main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
