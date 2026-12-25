import { onScopeDispose, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { clearDraft, readDraft, writeDraft } from './localDraft'

const SAVE_DELAY = 1000

interface DraftSession<T> {
  key: string
  /** `updatedAt` of the saved content, empty for new content. */
  updatedAt: string
  /** Fields that must stay as saved when a draft is restored. */
  keep?: Partial<T>
}

/** Keeps unsaved edits in this browser and asks before they are thrown away. */
export function useDraftGuard<T extends object>(
  form: T,
  // eslint-disable-next-line no-unused-vars -- Parameter name is a type annotation.
  payload: (value: T) => T
) {
  const note = ref('')
  let session: DraftSession<T> | null = null
  let baseline = ''
  let timer: ReturnType<typeof setTimeout> | undefined
  let confirming = false

  const snapshot = () => JSON.stringify(payload(form))
  const isDirty = () => snapshot() !== baseline

  function store() {
    clearTimeout(timer)
    if (!session) return
    if (!isDirty()) {
      clearDraft(session.key)
      note.value = ''
      return
    }
    const now = new Date()
    const stored = writeDraft(session.key, {
      value: payload(form),
      savedAt: now.toISOString(),
      baseUpdatedAt: session.updatedAt
    })
    const time = now.toLocaleTimeString('zh-CN', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    })
    note.value = stored
      ? `未保存，已暂存在本机 ${time}`
      : '未保存，本机暂存失败，请尽快保存'
  }

  /** Call after the form shows the saved content. Offers a stored draft. */
  async function start(next: DraftSession<T>) {
    clearTimeout(timer)
    session = null
    note.value = ''
    baseline = snapshot()
    const draft = readDraft<T>(next.key)
    const restored = draft && payload({ ...form, ...draft.value, ...next.keep })
    if (draft && restored && JSON.stringify(restored) !== baseline) {
      const time = new Date(draft.savedAt).toLocaleString('zh-CN')
      const newer =
        draft.baseUpdatedAt === next.updatedAt
          ? ''
          : '暂存之后这篇内容又保存过，恢复会用草稿替换较新的内容。'
      try {
        await ElMessageBox.confirm(
          `本机有 ${time} 暂存的未保存内容，是否恢复？${newer}不恢复会删除这份草稿。`,
          '恢复草稿',
          {
            confirmButtonText: '恢复草稿',
            cancelButtonText: '不恢复',
            distinguishCancelAndClose: true,
            showClose: false,
            closeOnClickModal: false,
            closeOnPressEscape: false,
            type: 'warning'
          }
        )
        Object.assign(form, restored)
      } catch (action) {
        if (action === 'cancel') clearDraft(next.key)
      }
    } else clearDraft(next.key)
    session = next
  }

  function finish() {
    clearTimeout(timer)
    if (session) clearDraft(session.key)
    session = null
    note.value = ''
  }

  /** Resolves to true when the editor may close. */
  async function confirmClose(): Promise<boolean> {
    if (confirming) return false
    if (isDirty()) {
      confirming = true
      try {
        // The default button keeps the edits, so Enter and Esc are both safe.
        await ElMessageBox.confirm(
          '有未保存的修改，关闭后将无法找回。',
          '未保存的修改',
          {
            confirmButtonText: '继续编辑',
            cancelButtonText: '放弃修改',
            distinguishCancelAndClose: true,
            type: 'warning'
          }
        )
        return false
      } catch (action) {
        if (action !== 'cancel') return false
      } finally {
        confirming = false
      }
    }
    finish()
    return true
  }

  watch(
    () => form,
    () => {
      clearTimeout(timer)
      if (session) timer = setTimeout(store, SAVE_DELAY)
    },
    { deep: true }
  )
  window.addEventListener('pagehide', store)
  onScopeDispose(() => {
    window.removeEventListener('pagehide', store)
    store()
  })

  return { note, start, confirmClose, finish }
}
