import { describe, expect, it } from 'vitest'
import { availableShortcuts } from './shortcuts'

const titles = (names: string[]) =>
  availableShortcuts(Object.fromEntries(names.map((name) => [name, {}]))).map(
    (item) => item.title
  )

describe('dashboard shortcuts', () => {
  it('keeps only the pages the current role can open', () => {
    expect(titles(['dashboard', 'upload', 'blogArticle'])).toEqual([
      '媒体库',
      '文章管理'
    ])
  })

  it('is empty for a role without any of the pages', () => {
    expect(titles(['dashboard', 'about'])).toEqual([])
  })
})
