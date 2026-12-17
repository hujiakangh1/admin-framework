import { describe, expect, it } from 'vitest'
import {
  buildImage,
  buildTable,
  insertBlock,
  prefixLines,
  wrapSelection
} from './markdownToolbar'

describe('Markdown toolbar text edits', () => {
  it('wraps the selection and keeps it selected', () => {
    const edit = wrapSelection('a word b', 2, 6, '**')
    expect(edit.text).toBe('a **word** b')
    expect(edit.text.slice(edit.selectionStart, edit.selectionEnd)).toBe('word')
  })

  it('uses a selected placeholder when nothing is selected', () => {
    const edit = wrapSelection('ab', 1, 1, '[', '](https://)', '链接文字')
    expect(edit.text).toBe('a[链接文字](https://)b')
    expect(edit.text.slice(edit.selectionStart, edit.selectionEnd)).toBe(
      '链接文字'
    )
  })

  it('prefixes every selected line and replaces an existing heading', () => {
    expect(prefixLines('one\ntwo', 1, 5, '- ').text).toBe('- one\n- two')
    expect(prefixLines('x\n## old\ny', 4, 4, '### ', /^#{1,6}\s+/).text).toBe(
      'x\n### old\ny'
    )
    expect(prefixLines('a\nb', 0, 3, (index) => `${index + 1}. `).text).toBe(
      '1. a\n2. b'
    )
  })

  it('separates inserted blocks from surrounding paragraphs', () => {
    expect(insertBlock('', 0, 0, '---').text).toBe('---\n')
    expect(insertBlock('before', 6, 6, '---').text).toBe('before\n\n---\n')
    expect(insertBlock('before\nafter', 6, 6, '---').text).toBe(
      'before\n\n---\n\nafter'
    )
    expect(insertBlock('a\n\nb', 3, 3, '---').text).toBe('a\n\n---\n\nb')
  })

  it('selects the requested range inside an inserted block', () => {
    const table = buildTable(2, 3)
    const edit = insertBlock('text', 4, 4, table.markdown, table.select)
    expect(edit.text.slice(edit.selectionStart, edit.selectionEnd)).toBe('列1')
  })

  it('builds a GFM table with clamped dimensions', () => {
    expect(buildTable(2, 2).markdown).toBe(
      '| 列1 | 列2 |\n| --- | --- |\n|  |  |\n|  |  |'
    )
    expect(buildTable(0, 0).markdown).toBe('| 列1 |\n| --- |\n|  |')
    expect(buildTable(99, 99).markdown.split('\n')).toHaveLength(52)
  })

  it('escapes image alt text and destinations', () => {
    expect(buildImage('uploads/file/a b(1).png', '图 [1]')).toBe(
      '![图 \\[1\\]](uploads/file/a%20b%281%29.png)'
    )
  })
})
