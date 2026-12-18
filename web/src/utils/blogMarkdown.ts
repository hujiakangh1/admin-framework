import DOMPurify from 'dompurify'
import { Marked } from 'marked'
import { markedHighlight } from 'marked-highlight'
import hljs from 'highlight.js'
import { getUrl } from '@/utils/image'

export interface TableOfContentsItem {
  depth: number
  id: string
  text: string
}
export interface RenderedMarkdown {
  html: string
  toc: TableOfContentsItem[]
}
export interface RenderBlogMarkdownOptions {
  /** Render single newlines as <br>, for fields that were plain text before. */
  breaks?: boolean
  /** Admin preview: show a visible warning where an image will be dropped. */
  flagBlockedImages?: boolean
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
const hasDotSegment = (value: string) =>
  value
    .split(/[?#]/)[0]
    .split('/')
    .some((part) =>
      ['.', '..'].includes(part.toLowerCase().replace(/%2e/g, '.'))
    )
export function safeBlogImage(value: string): string {
  if (hasDotSegment(value)) return ''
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

const escapeAttribute = (value: string) =>
  value.replace(
    /[&<>"']/g,
    (char) =>
      ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[
        char
      ] as string
  )
// Media library paths are resolved like covers; anything that is not a safe
// raster image is dropped before sanitizing.
// Body images must be media library uploads, referenced by their relative
// library path (e.g. uploads/file/a.png); external and absolute URLs are dropped.
const blogImageSource = (href: string) =>
  /^[a-zA-Z0-9_-]+\//.test(href) && safeBlogImage(href)
    ? safeBlogImage(getUrl(href))
    : ''
// Marks images produced by the renderer for this call, so raw HTML <img> tags
// (which cannot know the marker) are removed after sanitizing.
let imageMarker = ''
let flagBlockedImages = false
const blockedImageNotice = (reason: string) =>
  `<span class="blog-blocked-image">⚠ ${escapeAttribute(reason)}</span>`
const newImageMarker = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, '0')
  ).join('')
// Marked hands over alt text already entity-escaped; decode before re-escaping.
const decodeEntities = (value: string) => {
  const textarea = document.createElement('textarea')
  textarea.innerHTML = value
  return textarea.value
}

const parser = new Marked(
  markedHighlight({
    langPrefix: 'hljs language-',
    highlight(code, language) {
      return language && hljs.getLanguage(language)
        ? hljs.highlight(code, { language }).value
        : hljs.highlightAuto(code).value
    }
  }),
  {
    renderer: {
      image({ href, title, text }) {
        const src = blogImageSource(href)
        if (!src)
          return flagBlockedImages
            ? blockedImageNotice(
                `非媒体库图片，保存会被拒绝、公开页不显示：${decodeEntities(href || '')}`
              )
            : ''
        const titleAttribute = title
          ? ` title="${escapeAttribute(decodeEntities(title))}"`
          : ''
        return `<img src="${escapeAttribute(src)}" alt="${escapeAttribute(decodeEntities(text))}"${titleAttribute} loading="lazy" data-blog-image="${imageMarker}">`
      }
    }
  }
)

export function renderBlogMarkdown(
  markdown: string,
  options: RenderBlogMarkdownOptions = {}
): RenderedMarkdown {
  imageMarker = newImageMarker()
  flagBlockedImages = Boolean(options.flagBlockedImages)
  const html = DOMPurify.sanitize(
    parser.parse(markdown || '', {
      async: false,
      breaks: Boolean(options.breaks)
    }) as string,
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
        'img',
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
      ALLOWED_ATTR: [
        'alt',
        'class',
        'href',
        'id',
        'loading',
        'rel',
        'src',
        'target',
        'title'
      ],
      FORBID_TAGS: [
        'button',
        'embed',
        'form',
        'iframe',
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
  // Only renderer images survive; each is validated again after sanitizing.
  container.querySelectorAll('img').forEach((image) => {
    const marked = image.getAttribute('data-blog-image') === imageMarker
    image.removeAttribute('data-blog-image')
    const src = marked ? safeBlogImage(image.getAttribute('src') || '') : ''
    if (!src && flagBlockedImages) {
      const notice = document.createElement('span')
      notice.className = 'blog-blocked-image'
      notice.textContent = '⚠ HTML 图片标签不会显示，请用工具栏从媒体库插入图片'
      image.replaceWith(notice)
    } else if (!src) image.remove()
    else {
      image.setAttribute('src', src)
      image.setAttribute('loading', 'lazy')
    }
  })
  return { html: container.innerHTML, toc }
}
