import { describe, expect, it, vi } from 'vitest'
import { renderBlogMarkdown } from './blogMarkdown'

vi.mock('@/utils/image', () => ({
  getUrl: (url: string) =>
    url.startsWith('http') ? url : `/api/${url.replace(/^\//, '')}`
}))

const images = (html: string) => {
  const container = document.createElement('div')
  container.innerHTML = html
  return [...container.querySelectorAll('img')]
}

describe('Blog Markdown images and line breaks', () => {
  it('renders media library images by their relative library path', () => {
    const html = renderBlogMarkdown(
      '![架构图](uploads/file/arch.png "总览")\n\n![Logo][logo]\n\n[logo]: uploads/file/logo.webp'
    ).html
    expect(html).toContain(
      '<img src="/api/uploads/file/arch.png" alt="架构图" title="总览" loading="lazy">'
    )
    expect(images(html).map((image) => image.getAttribute('src'))).toEqual([
      '/api/uploads/file/arch.png',
      '/api/uploads/file/logo.webp'
    ])
  })

  it('drops external, absolute, unsafe and non-raster images', () => {
    const html = renderBlogMarkdown(
      [
        '![外链](https://cdn.example.test/a.webp)',
        '![绝对路径](/api/uploads/file/a.png)',
        '![协议相对](//evil.test/a.png)',
        '![svg](uploads/file/x.svg)',
        '![js](javascript:alert(1))',
        '![data](data:image/png;base64,AAAA)',
        '![up](../private/a.png)',
        '![enc](uploads/%2e%2e/private/a.png)'
      ].join('\n\n')
    ).html
    expect(images(html)).toHaveLength(0)
  })

  it('removes raw HTML images even when they forge the renderer marker', () => {
    const html = renderBlogMarkdown(
      [
        '<img src="uploads/file/a.png">',
        '<img src="https://example.test/ok.png" onerror="alert(1)">',
        '<img src="/api/uploads/file/a.png" data-blog-image="">'
      ].join('\n\n')
    ).html
    expect(images(html)).toHaveLength(0)
    expect(html).not.toMatch(/onerror|data-blog-image/)
  })

  it('escapes alt text so it cannot break out of the attribute', () => {
    const [image] = images(
      renderBlogMarkdown('![a" onerror="alert(1)](uploads/file/a.png)').html
    )
    expect(image.getAttributeNames().sort()).toEqual(['alt', 'loading', 'src'])
    expect(image.alt).toBe('a" onerror="alert(1)')
  })

  it('keeps single line breaks only when requested', () => {
    expect(renderBlogMarkdown('one\ntwo').html).not.toContain('<br>')
    expect(renderBlogMarkdown('one\ntwo', { breaks: true }).html).toContain(
      'one<br>two'
    )
  })
})
