import { disposePinia, getActivePinia, setActivePinia } from 'pinia'
import { afterEach } from 'vitest'

// Unmounting an app does not dispose its stores. The user store polls the
// cookies until then, also after jsdom is gone.
afterEach(() => {
  const pinia = getActivePinia()
  if (!pinia) return
  disposePinia(pinia)
  setActivePinia(undefined)
})
