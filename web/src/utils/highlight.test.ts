import { readdir, readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import hljs from './highlight'

const src = path.resolve(__dirname, '..')
const read = (file: string) => readFile(path.join(src, file), 'utf8')

describe('Code highlighting languages', () => {
  it.each([
    'csharp',
    'cs',
    'sql',
    'python',
    'vbnet',
    'javascript',
    'typescript',
    'go',
    'json',
    'xml',
    'html',
    'bash',
    'powershell',
    'dockerfile',
    'nginx'
  ])('knows %s', (language) => {
    expect(hljs.getLanguage(language)).toBeTruthy()
  })

  it('does not ship languages the site has no use for', () => {
    expect(hljs.getLanguage('isbl')).toBeUndefined()
    expect(hljs.listLanguages().length).toBeLessThan(45)
  })

  it('is the only place that loads highlight.js', async () => {
    const files = (await readdir(src, { recursive: true })).filter(
      (file) => /\.(ts|vue)$/.test(file) && !file.endsWith('.test.ts')
    )
    const importers = []
    for (const file of files)
      if (/from 'highlight\.js/.test(await read(file))) importers.push(file)
    expect(importers).toEqual([path.join('utils', 'highlight.ts')])
  })
})

describe('Public pages without article text', () => {
  it.each([
    'view/public/home/index.vue',
    'view/public/about/index.vue',
    'view/public/layout/index.vue',
    'components/public/ArticleCard.vue',
    'components/public/CaseCard.vue',
    'components/public/CertificationCard.vue',
    'components/public/CertificationGallery.vue',
    'components/public/ContactPanel.vue',
    'components/public/ContentCover.vue',
    'components/public/ProjectCard.vue'
  ])('%s does not load the article renderer', async (file) => {
    expect(await read(file)).not.toMatch(/blogMarkdown|MarkdownArticle/)
  })
})
