import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import config from '@/core/config'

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
    expect(meta('property="og:image"')).toBe('%VITE_BASE_PATH%/share-cover.png')
    expect(config.blogName).toBe(page.title)
    expect(config.blogDescription).toBe(description)
  })

  it('marks what the server replaces on article and case pages', async () => {
    const source = await read('index.html')
    const parts = source.split(/<!-- page-meta:(?:start|end) -->/)
    expect(parts).toHaveLength(3)
    const [before, marked, after] = parts
    const perPage =
      /<title>|name="description"|property="og:(?:type|title|description|image|url)"/g
    expect(marked.match(perPage)).toHaveLength(6)
    expect(`${before}${after}`).not.toMatch(perPage)
    expect(marked).not.toMatch(/og:site_name|og:locale|<link|<script|<style/)
  })

  it('has a share image of the size chat tools expect', async () => {
    const image = await readFile(path.join(web, 'public/share-cover.png'))
    expect(image.subarray(1, 4).toString()).toBe('PNG')
    expect([image.readUInt32BE(16), image.readUInt32BE(20)]).toEqual([
      1200, 630
    ])
    expect(image.length).toBeLessThan(300 * 1024)
  })

  it('keeps job-seeking and framework wording out', async () => {
    expect(await read('index.html')).not.toMatch(
      /求职|后台管理框架|全栈开发框架/
    )
  })
})

describe('robots.txt', () => {
  it('hides admin pages only and names the sitemap', async () => {
    const site = (await read('.env.production')).match(
      /^VITE_BASE_PATH\s*=\s*(\S+)/m
    )?.[1]
    const lines = (await read('public/robots.txt')).trim().split(/\r?\n/)
    expect(lines).toEqual([
      'User-agent: *',
      'Disallow: /admin',
      'Disallow: /layout',
      'Disallow: /login',
      'Disallow: /init',
      'Disallow: /scanUpload',
      'Disallow: /timesheet',
      '',
      `Sitemap: ${site}/sitemap.xml`
    ])
  })
})
