import { useRoute } from 'vue-router'
import { reactive } from 'vue'

export const useBtnAuth = (): Record<string, unknown> => {
  const route = useRoute()
  return (route.meta.btns as Record<string, unknown>) || reactive({})
}
