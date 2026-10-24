import { describe, expect, it } from 'vitest'
import { renderBlogMarkdown } from './blogMarkdown'

describe('renderBlogMarkdown', () => {
  it('removes executable and event-handler vectors', () => {
    const html = renderBlogMarkdown(
      '<script>alert(1)</script><img src=x onerror="alert(2)"><p onclick="alert(3)">x</p>'
    ).html
    expect(html).not.toMatch(/script|onerror|onclick|alert\(/i)
    expect(html).not.toContain('<img')
  })

  it('removes dangerous protocols and SVG payloads', () => {
    const html = renderBlogMarkdown(
      '[bad](javascript:alert(1)) [data](data:text/html;base64,PHNjcmlwdD4) <svg onload="alert(1)"></svg>'
    ).html
    expect(html).not.toMatch(/javascript:|data:|<svg|onload/i)
  })

  it('keeps safe headings, tables, code, and external links', () => {
    const rendered = renderBlogMarkdown(
      '# 标题\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n```go\nfmt.Println("ok")\n```\n\n[官网](https://example.test)'
    )
    expect(rendered.html).toContain('<h1 id="标题">标题</h1>')
    expect(rendered.html).toContain('<table>')
    expect(rendered.html).toContain('language-go')
    expect(rendered.html).toContain('target="_blank"')
    expect(rendered.html).toContain('rel="noopener noreferrer"')
    expect(rendered.toc).toEqual([])
  })

  it('creates stable unique heading IDs and only includes h2-h3 in the TOC', () => {
    const rendered = renderBlogMarkdown(
      '# Intro\n\n## First heading\n\n### Child heading\n\n## First heading'
    )
    expect(rendered.html).toContain('<h1 id="intro">Intro</h1>')
    expect(rendered.html).toContain('<h2 id="first-heading">First heading</h2>')
    expect(rendered.html).toContain('<h2 id="first-heading-2">First heading</h2>')
    expect(rendered.toc).toEqual([
      { depth: 2, id: 'first-heading', text: 'First heading' },
      { depth: 3, id: 'child-heading', text: 'Child heading' },
      { depth: 2, id: 'first-heading-2', text: 'First heading' }
    ])
  })

  it('keeps only https links in a new tab', () => {
    const html = renderBlogMarkdown(
      '[external](https://example.test) [mail](mailto:test@example.test) [local](/articles) [anchor](#part)'
    ).html
    expect(html).toContain('href="https://example.test" target="_blank"')
    expect(html).toContain('href="mailto:test@example.test"')
    expect(html).toContain('href="/articles"')
    expect(html).toContain('href="#part"')
    expect(html.match(/target="_blank"/g)).toHaveLength(1)
  })

  it('returns sanitized stable output for malformed HTML', () => {
    const rendered = renderBlogMarkdown('<div><strong>safe</div><a href="//evil.test">x')
    expect(rendered.html).toContain('<strong>safe</strong>')
    expect(rendered.html).not.toContain('evil.test')
  })
})
