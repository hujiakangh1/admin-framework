import { readFile } from 'node:fs/promises'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

const src = path.resolve(__dirname, '../..')
const read = (file: string) => readFile(path.join(src, file), 'utf8')

const files = {
  home: 'view/public/home/index.vue',
  about: 'view/public/about/index.vue',
  caseDetail: 'view/public/cases/detail.vue',
  contact: 'components/public/ContactPanel.vue',
  profileForm: 'view/blog/components/ProfileForm.vue'
}

describe('Public blog copy for a professional, job-neutral audience', () => {
  it('home page leads with work and results', async () => {
    const home = await read(files.home)
    for (const text of [
      '看我做过的项目',
      '>技术文章<',
      '二次开发 · 系统集成 · 全栈交付',
      '我能负责的工作。',
      '<h2>代表项目</h2>',
      '每个项目写清：我负责什么、解决了什么问题、带来了什么结果。'
    ])
      expect(home).toContain(text)
  })

  it('about page presents experience, skills and way of working', async () => {
    const about = await read(files.about)
    for (const text of [
      'ABOUT / EXPERIENCE',
      '经历、技术能力与工作方式。',
      '<h2>工作经历</h2>',
      '<h2>技术能力</h2>',
      '<h2>工作方式</h2>'
    ])
      expect(about).toContain(text)
  })

  it('contact panel and case detail invite job and peer contact', async () => {
    const contact = await read(files.contact)
    expect(contact).toContain('欢迎联系。')
    expect(contact).toContain('工作机会、技术交流，欢迎通过以下渠道联系。')
    expect(await read(files.caseDetail)).toContain('了解我的经历 ↗')
  })

  it('admin profile labels match the public about page', async () => {
    const form = await read(files.profileForm)
    for (const label of ['工作经历', '技术能力', '工作方式'])
      expect(form).toContain(`label: '${label}'`)
  })

  it('no client-oriented or job-seeking wording remains', async () => {
    for (const file of Object.values(files)) {
      const source = await read(file)
      for (const banned of ['项目合作', '协作方式', 'COLLABORATION', '求职'])
        expect(source, `${file} contains ${banned}`).not.toContain(banned)
    }
  })
})
