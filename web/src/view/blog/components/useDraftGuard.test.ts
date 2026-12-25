import { effectScope, nextTick, reactive, type EffectScope } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ElMessageBox } from 'element-plus'
import { articlePayload } from './editor'
import { readDraft, writeDraft } from './localDraft'
import { useDraftGuard } from './useDraftGuard'
import type { SaveArticlePayload } from '@/types/blog'

vi.mock('element-plus', () => ({ ElMessageBox: { confirm: vi.fn() } }))

const KEY = 'draft-under-test'
const confirm = vi.mocked(ElMessageBox.confirm)
const choose = (action: 'confirm' | 'cancel' | 'close') =>
  action === 'confirm'
    ? confirm.mockResolvedValueOnce('confirm' as never)
    : confirm.mockRejectedValueOnce(action)
const stored = () => readDraft<SaveArticlePayload>(KEY)

let scope: EffectScope
function open(saved: Partial<SaveArticlePayload> = {}) {
  const form = reactive(articlePayload(saved))
  scope = effectScope()
  const guard = scope.run(() => useDraftGuard(form, articlePayload))!
  return { form, guard }
}
async function edit(form: SaveArticlePayload, title: string, wait = 1000) {
  form.title = title
  await nextTick()
  vi.advanceTimersByTime(wait)
}

describe('Unsaved draft guard', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime('2026-12-25T02:32:00Z')
    window.localStorage.clear()
    confirm.mockReset()
  })
  afterEach(() => {
    scope?.stop()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('stores edits about a second after typing stops', async () => {
    const { form, guard } = open({ title: '原题' })
    await guard.start({ key: KEY, updatedAt: 't1' })
    await edit(form, '新题', 500)
    expect(stored()).toBeNull()
    vi.advanceTimersByTime(500)
    expect(stored()).toMatchObject({
      value: { title: '新题' },
      baseUpdatedAt: 't1'
    })
    expect(guard.note.value).toMatch(/^未保存，已暂存在本机 \d{2}:\d{2}$/)
  })

  it('drops the stored draft when edits are undone by hand', async () => {
    const { form, guard } = open({ title: '原题' })
    await guard.start({ key: KEY, updatedAt: '' })
    await edit(form, '新题')
    await edit(form, '原题')
    expect(stored()).toBeNull()
    expect(guard.note.value).toBe('')
  })

  it('says so when the draft cannot be stored', async () => {
    const { form, guard } = open()
    await guard.start({ key: KEY, updatedAt: '' })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('full', 'QuotaExceededError')
    })
    await edit(form, '新题')
    expect(guard.note.value).toBe('未保存，本机暂存失败，请尽快保存')
  })

  it('stores immediately when the page is closed or left', async () => {
    const { form, guard } = open()
    await guard.start({ key: KEY, updatedAt: '' })
    await edit(form, '关闭前', 0)
    window.dispatchEvent(new Event('pagehide'))
    expect(stored()?.value.title).toBe('关闭前')
    await edit(form, '离开前', 0)
    scope.stop()
    expect(stored()?.value.title).toBe('离开前')
  })

  it('leaves nothing behind after a successful save', async () => {
    const { form, guard } = open()
    await guard.start({ key: KEY, updatedAt: '' })
    await edit(form, '第一版')
    await edit(form, '第二版', 0)
    guard.finish()
    vi.advanceTimersByTime(5000)
    window.dispatchEvent(new Event('pagehide'))
    scope.stop()
    expect(stored()).toBeNull()
  })

  it('closes without asking when nothing changed', async () => {
    const { guard } = open({ title: '原题' })
    await guard.start({ key: KEY, updatedAt: '' })
    await expect(guard.confirmClose()).resolves.toBe(true)
    expect(confirm).not.toHaveBeenCalled()
  })

  it.each(['confirm', 'close'] as const)(
    'keeps editing and the draft when the close prompt ends with %s',
    async (action) => {
      const { form, guard } = open()
      await guard.start({ key: KEY, updatedAt: '' })
      await edit(form, '新题')
      choose(action)
      await expect(guard.confirmClose()).resolves.toBe(false)
      expect(stored()?.value.title).toBe('新题')
    }
  )

  it('discards the draft only when the user chooses to', async () => {
    const { form, guard } = open()
    await guard.start({ key: KEY, updatedAt: '' })
    await edit(form, '新题')
    choose('cancel')
    await expect(guard.confirmClose()).resolves.toBe(true)
    expect(stored()).toBeNull()
  })

  it('asks only once while the close prompt is open', async () => {
    const { form, guard } = open()
    await guard.start({ key: KEY, updatedAt: '' })
    await edit(form, '新题')
    confirm.mockReturnValueOnce(new Promise(() => {}) as never)
    void guard.confirmClose()
    await expect(guard.confirmClose()).resolves.toBe(false)
    expect(confirm).toHaveBeenCalledOnce()
  })

  describe('with a stored draft', () => {
    const store = (value: Partial<SaveArticlePayload>, baseUpdatedAt = 't1') =>
      writeDraft(KEY, {
        value: articlePayload(value),
        savedAt: '2026-12-25T01:00:00.000Z',
        baseUpdatedAt
      })

    it('restores it on request and still counts as unsaved', async () => {
      store({ title: '草稿', contentMarkdown: '正文' })
      const { form, guard } = open({ title: '原题' })
      choose('confirm')
      await guard.start({ key: KEY, updatedAt: 't1' })
      expect(form).toMatchObject({ title: '草稿', contentMarkdown: '正文' })
      expect(String(confirm.mock.calls[0][0])).not.toContain('较新')
      choose('confirm')
      await expect(guard.confirmClose()).resolves.toBe(false)
    })

    it('removes it when declined', async () => {
      store({ title: '草稿' })
      const { form, guard } = open({ title: '原题' })
      choose('cancel')
      await guard.start({ key: KEY, updatedAt: 't1' })
      expect(form.title).toBe('原题')
      expect(stored()).toBeNull()
    })

    it('warns when the saved content is newer than the draft', async () => {
      store({ title: '草稿' })
      const { guard } = open({ title: '原题' })
      choose('confirm')
      await guard.start({ key: KEY, updatedAt: 't2' })
      expect(String(confirm.mock.calls[0][0])).toContain('较新')
    })

    it('keeps locked fields from the saved content', async () => {
      store({ title: '草稿', slug: 'old-slug' })
      const { form, guard } = open({ title: '原题', slug: 'live-slug' })
      choose('confirm')
      await guard.start({
        key: KEY,
        updatedAt: 't1',
        keep: { slug: 'live-slug' }
      })
      expect(form).toMatchObject({ title: '草稿', slug: 'live-slug' })
    })

    it('keeps saved values for fields an older draft does not have', async () => {
      writeDraft(KEY, {
        value: { title: '草稿' },
        savedAt: '2026-12-25T01:00:00.000Z',
        baseUpdatedAt: 't1'
      })
      const { form, guard } = open({ title: '原题', seoDescription: '描述' })
      choose('confirm')
      await guard.start({ key: KEY, updatedAt: 't1' })
      expect(form).toMatchObject({ title: '草稿', seoDescription: '描述' })
    })

    it('does not ask when it matches the saved content', async () => {
      store({ title: '原题' })
      const { guard } = open({ title: '原题' })
      await guard.start({ key: KEY, updatedAt: 't1' })
      expect(confirm).not.toHaveBeenCalled()
      expect(stored()).toBeNull()
    })
  })
})
