import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const web = path.resolve(__dirname, '../../..')
const read = (file: string) => readFile(path.join(web, file), 'utf8')
const description =
  '金蝶云星空 ERP 工程师的技术笔记与项目实践，记录 BOS 二次开发、系统集成与流程优化。'

describe('Site description for search and shared links', () => {
  it('is in the page source, where chat tools and crawlers read it', async () => {
    const page = new DOMParser().parseFromString(
      await read('index.html'),
      'text/html'
    )
    const meta = (selector: string) =>
      page.querySelector(`meta[${selector}]`)?.getAttribute('content')
    expect(meta('name="description"')).toBe(description)
    expect(meta('name="keywords"')).toBe(
      '金蝶云星空,ERP,BOS 二次开发,系统集成,流程优化'
    )
    expect(meta('property="og:type"')).toBe('website')
    expect(meta('property="og:locale"')).toBe('zh_CN')
    expect(meta('property="og:site_name"')).toBe(page.title)
    expect(meta('property="og:title"')).toBe(
      `${page.title} · 金蝶云星空 ERP 工程师`
    )
    expect(meta('property="og:description"')).toBe(description)
  })

  it('keeps job-seeking and framework wording out', async () => {
    expect(await read('index.html')).not.toMatch(
      /求职|后台管理框架|全栈开发框架/
    )
  })
})

describe('robots.txt', () => {
  it('hides admin pages only', async () => {
    const lines = (await read('public/robots.txt')).trim().split(/\r?\n/)
    expect(lines).toEqual([
      'User-agent: *',
      'Disallow: /admin',
      'Disallow: /layout',
      'Disallow: /login',
      'Disallow: /init',
      'Disallow: /scanUpload'
    ])
  })
})
