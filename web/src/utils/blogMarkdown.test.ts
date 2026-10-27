import { describe, expect, it } from 'vitest'
import {
  renderBlogMarkdown,
  sanitizeBlogHref,
  safeBlogImage
} from './blogMarkdown'

describe('safe Blog Markdown boundary', () => {
  it('removes scripts, event attributes, images, SVG, styles and unsafe URLs', () => {
    const { html } = renderBlogMarkdown(
      '<script>alert(1)</script><img src=x onerror="alert(2)"><p onclick="alert(3)" style="color:red">text</p>\n\n[bad](javascript:alert(1)) [data](data:text/html;base64,abc) <svg onload="alert(1)"></svg>'
    )
    expect(html).not.toMatch(
      /<script|onerror|onclick|alert\(|<img|javascript:|data:|<svg|onload|style=/i
    )
  })
  it('renders headings, duplicate-safe TOC, tables and highlighted text', () => {
    const { html, toc } = renderBlogMarkdown(
      '# 标题\n\n## 实现\n\n## 实现\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```go\nfmt.Println("ok")\n```\n\n[官网](https://example.test)'
    )
    expect(html).toContain('<h1 id="标题">标题</h1>')
    expect(html).toContain('<table>')
    expect(html).toContain('language-go')
    expect(html).toContain('target="_blank"')
    expect(html).toContain('rel="noopener noreferrer"')
    expect(toc).toEqual([
      { depth: 2, id: '实现', text: '实现' },
      { depth: 2, id: '实现-2', text: '实现' }
    ])
  })
  it('cleans malformed markup and prevents link protocol obfuscation', () => {
    const { html } = renderBlogMarkdown(
      '<div><strong>safe</div><a href="//evil.test">x</a><a href="java&#x0a;script:alert(1)">bad</a>'
    )
    expect(html).toContain('<strong>safe</strong>')
    expect(html).not.toMatch(/evil.test|javascript|alert\(/)
    for (const value of [
      '//evil.test',
      'javascript:alert(1)',
      'data:text/html,x',
      '/\\evil.test',
      ' https://safe.test'
    ])
      expect(sanitizeBlogHref(value)).toBe('')
    expect(sanitizeBlogHref('/articles/hello')).toBe('/articles/hello')
    expect(safeBlogImage('data:image/png,abc')).toBe('')
    expect(safeBlogImage('uploads/file/cover.png')).toBe(
      '/uploads/file/cover.png'
    )
    expect(safeBlogImage('../private/cover.png')).toBe('')
  })
})
