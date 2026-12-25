import { describe, expect, it } from 'vitest'
import { renderBlogMarkdown } from './blogMarkdown'
import { safeBlogImage, sanitizeBlogHref } from './blogSafeUrl'

describe('Blog Markdown transport and image security regressions', () => {
  it('removes obfuscated protocols and keeps malformed HTML inert', () => {
    const rendered = renderBlogMarkdown('<div><strong>safe</div><a href="//evil.test">x</a><a href="java&#x0a;script:alert(1)">bad</a>')
    expect(rendered.html).toContain('<strong>safe</strong>')
    expect(rendered.html).not.toMatch(/evil.test|javascript|alert\(/)
    for (const href of ['//evil.test', 'javascript:alert(1)', 'data:text/html,x', '/\\evil.test', ' https://safe.test']) {
      expect(sanitizeBlogHref(href)).toBe('')
    }
  })

  it('normalizes library raster paths and rejects unsafe image destinations', () => {
    expect(safeBlogImage('uploads/file/cover.png')).toBe('/uploads/file/cover.png')
    expect(safeBlogImage('data:image/png,abc')).toBe('')
    expect(safeBlogImage('../private/cover.png')).toBe('')
    expect(safeBlogImage('https://example.test/payload.svg')).toBe('')
  })
})
