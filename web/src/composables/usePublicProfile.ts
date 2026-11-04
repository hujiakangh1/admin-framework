import { readonly, ref } from 'vue'
import { getPublicSiteProfile } from '@/api/blog/public'
import type { PublicSiteProfile } from '@/types/blog'

const profile = ref<PublicSiteProfile | null>(null)
const loading = ref(false)
const error = ref(false)
let pending: Promise<void> | null = null
async function load(force = false): Promise<void> {
  if (pending) return pending
  if (profile.value && !force) return
  loading.value = true
  error.value = false
  pending = (async () => {
    try {
      const response = await getPublicSiteProfile()
      if (response.code !== 0) throw new Error('profile unavailable')
      profile.value = {
        ...response.data,
        certifications: response.data.certifications ?? []
      }
    } catch {
      error.value = true
    } finally {
      loading.value = false
      pending = null
    }
  })()
  return pending
}
export function usePublicProfile() {
  return {
    profile: readonly(profile),
    loading: readonly(loading),
    error: readonly(error),
    load
  }
}
