import { effectScope, reactive } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePublicDetail } from './usePublicContent'

const route = reactive({
  params: { slug: 'some-slug' },
  meta: { public: true },
  query: {}
})
vi.mock('vue-router', () => ({ useRoute: () => route }))

const open = async (code: number, msg: string) => {
  const scope = effectScope()
  const detail = scope.run(() =>
    usePublicDetail(async () => ({ code, msg, data: { title: '文章' } }))
  )!
  await vi.waitFor(() => expect(detail.loading.value).toBe(false))
  scope.stop()
  return detail
}

describe('Browser title of a detail page', () => {
  beforeEach(() => {
    document.title = '技术文章 - ERP工程手记'
  })

  it('says so when the content does not exist', async () => {
    expect((await open(7, '内容不存在')).missing.value).toBe(true)
    expect(document.title).toBe('页面不存在 - ERP工程手记')
  })

  it('stays when the content is there or could not be loaded', async () => {
    expect((await open(0, '获取成功')).item.value).toEqual({ title: '文章' })
    expect((await open(7, '内容暂不可用')).error.value).toBe(true)
    expect(document.title).toBe('技术文章 - ERP工程手记')
  })
})
