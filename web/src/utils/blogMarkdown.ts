import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import { markedHighlight } from 'marked-highlight'
import hljs from 'highlight.js'

export interface TableOfContentsItem {
  depth: number
  id: string
  text: string
}
export interface RenderedMarkdown {
  html: string
  toc: TableOfContentsItem[]
}

const hasControls = (value: string) =>
  [...value].some(
    (char) => char.charCodeAt(0) < 32 || char.charCodeAt(0) === 127
  )
export function sanitizeBlogHref(value: string): string {
  if (
    !value ||
    value !== value.trim() ||
    hasControls(value) ||
    value.includes('\\') ||
    value.startsWith('//')
  )
    return ''
  if (value.startsWith('#') || value.startsWith('/')) return value
  try {
    const url = new URL(value)
    if (
      ['https:', 'http:', 'mailto:'].includes(url.protocol) &&
      !url.username &&
      !url.password
    )
      return value
  } catch {
    /* Invalid destinations have no href. */
  }
  return ''
}
export function safeBlogImage(value: string): string {
  if (
    /^[a-zA-Z0-9_-]+\//.test(value) &&
    !value.split('/').some((part) => part === '..' || part === '.')
  )
    value = `/${value}`
  const safe = sanitizeBlogHref(value)
  if (!safe || safe.startsWith('#') || safe.startsWith('mailto:')) return ''
  try {
    const parsed = new URL(safe, window.location.origin)
    return /\.(png|jpe?g|gif|webp|avif)$/i.test(parsed.pathname) ? safe : ''
  } catch {
    return ''
  }
}

const parser = new Marked(
  markedHighlight({
    langPrefix: 'hljs language-',
    highlight(code, language) {
      return language && hljs.getLanguage(language)
        ? hljs.highlight(code, { language }).value
        : hljs.highlightAuto(code).value
    }
  })
)

export function renderBlogMarkdown(markdown: string): RenderedMarkdown {
  const html = DOMPurify.sanitize(
    parser.parse(markdown || '', { async: false }) as string,
    {
      ALLOWED_TAGS: [
        'a',
        'abbr',
        'b',
        'blockquote',
        'br',
        'code',
        'del',
        'em',
        'h1',
        'h2',
        'h3',
        'h4',
        'h5',
        'h6',
        'hr',
        'li',
        'ol',
        'p',
        'pre',
        's',
        'span',
        'strong',
        'table',
        'tbody',
        'td',
        'th',
        'thead',
        'tr',
        'ul'
      ],
      ALLOWED_ATTR: ['class', 'href', 'id', 'rel', 'target', 'title'],
      FORBID_TAGS: [
        'button',
        'embed',
        'form',
        'iframe',
        'img',
        'input',
        'math',
        'object',
        'script',
        'style',
        'svg'
      ],
      FORBID_ATTR: ['style'],
      ALLOWED_URI_REGEXP: /^(?:(?:https?|mailto):|\/(?!\/)|#)/i
    }
  )
  const container = document.createElement('div')
  container.innerHTML = html
  const ids = new Set<string>()
  const toc: TableOfContentsItem[] = []
  // Generate IDs only from sanitized text, so HTML cannot contaminate attributes.
  container.querySelectorAll('h1,h2,h3,h4,h5,h6').forEach((heading) => {
    const text = heading.textContent?.trim() || ''
    const base =
      [...text]
        .filter((char) => char.charCodeAt(0) >= 32)
        .join('')
        .replace(/["'<>[\]]/g, '')
        .replace(/\s+/g, '-')
        .toLowerCase() || 'section'
    let id = base
    let suffix = 2
    while (ids.has(id)) id = `${base}-${suffix++}`
    ids.add(id)
    heading.id = id
    const depth = Number(heading.tagName.slice(1))
    if (depth === 2 || depth === 3) toc.push({ depth, id, text })
  })
  container.querySelectorAll('a').forEach((anchor) => {
    const href = sanitizeBlogHref(anchor.getAttribute('href') || '')
    anchor.removeAttribute('target')
    anchor.removeAttribute('rel')
    if (!href) anchor.removeAttribute('href')
    else {
      anchor.setAttribute('href', href)
      if (/^https?:/i.test(href)) {
        anchor.target = '_blank'
        anchor.rel = 'noopener noreferrer'
      }
    }
  })
  return { html: container.innerHTML, toc }
}
