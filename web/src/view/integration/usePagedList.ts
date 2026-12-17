import { ref } from 'vue'
import type { ApiResponse } from '@/types/api'
import type { PageParams, PageResult } from '@/types/integration'

// Shared list state for integration tables. A failed load keeps the last
// rows and sets `error` so the page can offer a retry.
export function usePagedList<T, P extends PageParams>(
  fetch: (_params: P) => Promise<ApiResponse<PageResult<T>>>,
  filters: () => Omit<P, 'page' | 'pageSize'>
) {
  const rows = ref<T[]>([])
  const page = ref(1)
  const pageSize = ref(10)
  const total = ref(0)
  const loading = ref(false)
  const error = ref(false)

  async function load() {
    loading.value = true
    error.value = false
    try {
      const response = await fetch({
        ...filters(),
        page: page.value,
        pageSize: pageSize.value
      } as P)
      if (response.code !== 0) throw new Error(response.msg)
      rows.value = (response.data.list ?? []) as T[]
      total.value = response.data.total
    } catch {
      error.value = true
    } finally {
      loading.value = false
    }
  }

  function search() {
    page.value = 1
    return load()
  }

  function changePage(value: number) {
    page.value = value
    return load()
  }

  function changeSize(value: number) {
    pageSize.value = value
    page.value = 1
    return load()
  }

  return {
    rows,
    page,
    pageSize,
    total,
    loading,
    error,
    load,
    search,
    changePage,
    changeSize
  }
}
