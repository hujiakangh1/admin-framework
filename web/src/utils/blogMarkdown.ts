import DOMPurify from 'dompurify'
import hljs from 'highlight.js'
import { Marked, Renderer } from 'marked'
import { markedHighlight } from 'marked-highlight'

export interface TableOfContentsItem {
  depth: number
  id: string
  text: string
}

export interface RenderedMarkdown {
  html: string
  toc: TableOfContentsItem[]
}

const sanitizeConfig = {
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

function headingText(raw: string): string {
  const element = document.createElement('div')
  element.innerHTML = raw
  return element.textContent ?? ''
}

function createHeadingID(text: string, headingIDs: Map<string, number>): string {
  const withoutControlCharacters = Array.from(text)
    .filter((character) => {
      const codePoint = character.charCodeAt(0)
      return codePoint >= 32 && codePoint !== 127
    })
    .join('')
  const base = withoutControlCharacters
    .trim()
    .replace(/\[/g, '')
    .replace(/\]/g, '')
    .replace(/["'{}<>`]/g, '')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .toLowerCase()
  const normalized = base || 'section'
  const count = (headingIDs.get(normalized) ?? 0) + 1
  headingIDs.set(normalized, count)
  return count === 1 ? normalized : `${normalized}-${count}`
}

export function sanitizeBlogHref(href: string): string | null {
  return /^(?:(?:https?|mailto):|\/(?!\/)|#)/i.test(href) ? href : null
}

export function renderBlogMarkdown(markdown: string): RenderedMarkdown {
  const toc: TableOfContentsItem[] = []
  const headingIDs = new Map<string, number>()
  const renderer = new Renderer()

  renderer.heading = ({ text, depth }) => {
    const plainText = headingText(text)
    const id = createHeadingID(plainText, headingIDs)
    if (depth === 2 || depth === 3) {
      toc.push({ depth, id, text: plainText })
    }
    return `<h${depth} id="${id}">${text}</h${depth}>\n`
  }

  const marked = new Marked(
    markedHighlight({
      langPrefix: 'language-',
      highlight(code, language) {
        return hljs.getLanguage(language)
          ? hljs.highlight(code, { language }).value
          : hljs.highlightAuto(code).value
      }
    }),
    { renderer }
  )
  const sanitized = DOMPurify.sanitize(marked.parse(markdown) as string, sanitizeConfig)
  const container = document.createElement('div')
  container.innerHTML = sanitized

  for (const anchor of container.querySelectorAll<HTMLAnchorElement>('a[href]')) {
    const href = anchor.getAttribute('href') ?? ''
    if (!sanitizeBlogHref(href)) {
      anchor.removeAttribute('href')
      anchor.removeAttribute('target')
      anchor.removeAttribute('rel')
      continue
    }
    if (href.toLowerCase().startsWith('https:')) {
      anchor.target = '_blank'
      anchor.rel = 'noopener noreferrer'
    } else {
      anchor.removeAttribute('target')
      anchor.removeAttribute('rel')
    }
  }

  return { html: container.innerHTML, toc }
}
