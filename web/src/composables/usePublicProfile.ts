import { readonly, ref } from 'vue'
import { getPublicSiteProfile } from '@/api/blog/public'
import type { PublicSiteProfile } from '@/types/blog'

const profile = ref<PublicSiteProfile | null>(null)
const loading = ref(false)
const error = ref(false)
let request: Promise<void> | null = null

export function usePublicProfile() {
  const load = async (force = false) => {
    if (profile.value && !force) {
      return
    }

    if (request && !force) {
      return request
    }

    loading.value = true
    error.value = false
    request = getPublicSiteProfile()
      .then((response) => {
        if (response.code !== 0) {
          throw new Error('Public profile request failed')
        }
        profile.value = response.data
      })
      .catch(() => {
        error.value = true
      })
      .finally(() => {
        loading.value = false
        request = null
      })

    return request
  }

  return {
    profile: readonly(profile),
    loading: readonly(loading),
    error: readonly(error),
    load
  }
}
