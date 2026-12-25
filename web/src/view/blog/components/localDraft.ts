export interface LocalDraft<T> {
  value: T
  savedAt: string
  /** `updatedAt` of the saved content the draft was started from. */
  baseUpdatedAt: string
}

export const draftKey = (
  userId: string,
  kind: 'article' | 'case',
  id?: number
): string => `blog-draft:${userId}:${kind}:${id ?? 'new'}`

export function readDraft<T>(key: string): LocalDraft<T> | null {
  try {
    const draft = JSON.parse(window.localStorage.getItem(key) || 'null')
    return draft?.value && typeof draft.value === 'object' ? draft : null
  } catch {
    // Blocked storage or damaged data: carry on without a draft.
    return null
  }
}

export function writeDraft<T>(key: string, draft: LocalDraft<T>): boolean {
  try {
    window.localStorage.setItem(key, JSON.stringify(draft))
    return true
  } catch {
    return false
  }
}

export function clearDraft(key: string): void {
  try {
    window.localStorage.removeItem(key)
  } catch {
    // Nothing could have been stored either.
  }
}
