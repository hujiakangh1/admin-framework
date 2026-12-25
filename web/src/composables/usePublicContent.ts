import { onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { ApiResponse } from '@/types/api'
import type { PageResult, PublicListParams } from '@/types/blog'
import getPageTitle from '@/utils/page'

export function usePublicFeed<T>(
  // eslint-disable-next-line no-unused-vars -- Parameter name is a type annotation.
  fetch: (params: PublicListParams) => Promise<ApiResponse<PageResult<T>>>
) {
  const items = shallowRef<T[]>([])
  const loading = ref(false)
  const error = ref(false)
  const page = ref(0)
  const hasMore = ref(false)
  async function load(more = false) {
    if (loading.value) return
    loading.value = true
    error.value = false
    const next = more ? page.value + 1 : 1
    try {
      const response = await fetch({ page: next, pageSize: 12 })
      if (response.code !== 0) throw new Error('feed unavailable')
      const list = response.data.list ?? []
      items.value = more ? [...items.value, ...list] : list
      page.value = next
      hasMore.value = items.value.length < response.data.total
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }
  onMounted(() => load())
  return { items, loading, error, hasMore, load }
}

export function usePublicDetail<T>(
  // eslint-disable-next-line no-unused-vars -- Parameter name is a type annotation.
  fetch: (slug: string) => Promise<ApiResponse<T>>
) {
  const route = useRoute()
  const item = shallowRef<T | null>(null)
  const loading = ref(false)
  const error = ref(false)
  const missing = ref(false)
  let generation = 0
  async function load() {
    const current = ++generation
    item.value = null
    loading.value = true
    error.value = false
    missing.value = false
    try {
      const response = await fetch(String(route.params.slug || ''))
      if (current !== generation) return
      if (response.code === 7 && response.msg === '内容不存在') {
        missing.value = true
        document.title = getPageTitle('页面不存在', route)
      } else if (response.code !== 0) error.value = true
      else item.value = response.data
    } catch {
      if (current === generation) error.value = true
    } finally {
      if (current === generation) loading.value = false
    }
  }
  watch(() => route.params.slug, load, { immediate: true })
  return { item, loading, error, missing, load }
}
