import { describe, expect, it, vi } from 'vitest'
import { renderBlogMarkdown } from './blogMarkdown'

vi.mock('@/utils/image', () => ({
  getUrl: (url: string) =>
    url.startsWith('http') ? url : `/api/${url.replace(/^\//, '')}`
}))

describe('Blog Markdown images and line breaks', () => {
  it('renders media library and https raster images', () => {
    const html = renderBlogMarkdown(
      '![架构图](uploads/file/arch.png "总览") ![远程](https://cdn.example.test/a.webp)'
    ).html
    expect(html).toContain(
      '<img src="/api/uploads/file/arch.png" alt="架构图" title="总览" loading="lazy">'
    )
    expect(html).toContain('src="https://cdn.example.test/a.webp"')
  })

  it('drops images with unsafe or non-raster destinations', () => {
    const html = renderBlogMarkdown(
      [
        '![svg](https://example.test/x.svg)',
        '![js](javascript:alert(1))',
        '![data](data:image/png;base64,AAAA)',
        '![up](../private/a.png)',
        '![enc](uploads/%2e%2e/private/a.png)',
        '<img src="/uploads/../private/a.png">',
        '<img src="data:image/png;base64,AAAA">',
        '<img src="https://example.test/ok.png" onerror="alert(1)" style="x">'
      ].join('\n\n')
    ).html
    expect(html).not.toMatch(/svg"|javascript|data:|private|onerror|style=/)
    expect(html).not.toContain('%2e')
    expect(html.match(/<img/g)).toHaveLength(1)
    expect(html).toContain('src="https://example.test/ok.png"')
  })

  it('escapes alt text so it cannot break out of the attribute', () => {
    const html = renderBlogMarkdown(
      '![a" onerror="alert(1)](uploads/file/a.png)'
    ).html
    const container = document.createElement('div')
    container.innerHTML = html
    const image = container.querySelector('img')
    expect(image?.getAttributeNames().sort()).toEqual(['alt', 'loading', 'src'])
    expect(image?.alt).toBe('a" onerror="alert(1)')
  })

  it('keeps single line breaks only when requested', () => {
    expect(renderBlogMarkdown('one\ntwo').html).not.toContain('<br>')
    expect(renderBlogMarkdown('one\ntwo', { breaks: true }).html).toContain(
      'one<br>two'
    )
  })
})
