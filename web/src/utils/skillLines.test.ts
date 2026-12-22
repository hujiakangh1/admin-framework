import { describe, expect, it } from 'vitest'
import { parseSkillLines } from './skillLines'

describe('parseSkillLines', () => {
  it('splits each line at its first colon and ignores blank lines', () => {
    expect(
      parseSkillLines('BOS 二次开发：表单插件。\r\n\r\n  集成: 金蝶：领星  ')
    ).toEqual([
      { name: 'BOS 二次开发', detail: '表单插件。' },
      { name: '集成', detail: '金蝶：领星' }
    ])
  })

  it('keeps a line without a name and detail pair whole', () => {
    for (const line of ['熟悉财务流程', '：只有说明', '只有名称：'])
      expect(parseSkillLines(line)).toEqual([{ name: '', detail: line }])
  })

  it('does not split inside a URL scheme', () => {
    expect(parseSkillLines('https://example.test/a')).toEqual([
      { name: '', detail: 'https://example.test/a' }
    ])
    expect(parseSkillLines('文档 https://example.test：说明')).toEqual([
      { name: '文档 https://example.test', detail: '说明' }
    ])
  })

  it('returns nothing for blank text', () => {
    expect(parseSkillLines(' \n ')).toEqual([])
  })
})
