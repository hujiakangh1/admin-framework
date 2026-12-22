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
