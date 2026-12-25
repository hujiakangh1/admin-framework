import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const src = path.resolve(__dirname, '../..')
const read = (file: string) => readFile(path.join(src, file), 'utf8')

function expectInOrder(source: string, markers: string[]) {
  const positions = markers.map((marker) => source.indexOf(marker))
  positions.forEach((position, index) =>
    expect(position, `missing ${markers[index]}`).toBeGreaterThan(-1)
  )
  expect(positions).toEqual([...positions].sort((a, b) => a - b))
}

describe('Case author role', () => {
  it('shows the role on cards only when it is filled in', async () => {
    expectInOrder(await read('components/public/CaseCard.vue'), [
      'item.resultSummary',
      'v-if="item.myRole"',
      '我的角色：',
      '了解项目'
    ])
  })

  it('shows the role between the summary and the technology stack', async () => {
    const detail = await read('view/public/cases/detail.vue')
    expectInOrder(detail, [
      'item.resultSummary',
      'v-if="item.myRole"',
      '我的角色：',
      'class="technology-stack"'
    ])
  })

  it('lets the admin edit the role within the stored limit', async () => {
    const form = await read('view/blog/components/CaseFormDialog.vue')
    expect(form).toContain('label="我的角色（选填）"')
    expect(form).toMatch(/v-model="form\.myRole"\s+maxlength="300"/)
  })
})

describe('Home page layout', () => {
  it('puts representative projects right after the introduction', async () => {
    expectInOrder(await read('view/public/home/index.vue'), [
      'class="public-hero"',
      'SELECTED WORK',
      'WHAT I DO',
      'PROFESSIONAL CERTIFICATIONS',
      'OPEN SOURCE',
      'ENGINEERING NOTES',
      '<ContactPanel'
    ])
  })

  it('shows capability cards without a link-like arrow', async () => {
    const home = await read('view/public/home/index.vue')
    const start = home.indexOf('class="capability-grid"')
    expect(start).toBeGreaterThan(-1)
    expect(home.slice(start, home.indexOf('</section>', start))).not.toContain(
      '↗'
    )
    expect(await read('style/public.scss')).not.toContain(
      '.capability-grid article > span:last-child'
    )
  })
})

describe('About page layout', () => {
  it('renders the avatar only from a safe image that loads', async () => {
    const about = await read('view/public/about/index.vue')
    expect(about).toContain('safeBlogImage(getUrl(')
    expect(about).toContain('v-if="avatar && !avatarFailed"')
    expect(about).toContain('@error="avatarFailed = true"')
  })

  it('lays out skills from the saved text', async () => {
    expect(await read('view/public/about/index.vue')).toContain(
      'parseSkillLines('
    )
  })
})

describe('Site header and footer', () => {
  it('shows the uploaded brand logo and falls back to the symbol', async () => {
    const layout = await read('view/public/layout/index.vue')
    expect(layout).toContain('safeBlogImage(getUrl(')
    expect(layout).toContain('v-if="logo && !logoFailed"')
    expect(layout).toContain('@error="logoFailed = true"')
    expectInOrder(layout, ['class="brand-logo"', 'v-else class="brand-symbol"'])
  })

  it('has no admin entry for visitors', async () => {
    expect(await read('view/public/layout/index.vue')).not.toMatch(
      /\/admin|内容管理/
    )
  })
})
