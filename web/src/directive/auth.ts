// 权限按钮展示指令
import { useUserStore } from '@/pinia/modules/user'
import type { App, ObjectDirective, Plugin } from 'vue'

type AuthorityBinding =
  | string
  | number
  | boolean
  | readonly (string | number)[]
  | null
  | undefined

export default {
  install: (app: App) => {
    const userStore = useUserStore()
    const authDirective: ObjectDirective<HTMLElement, AuthorityBinding> = {
      // 当被绑定的元素插入到 DOM 中时……
      mounted(el, binding) {
        const userInfo = userStore.userInfo
        if (!binding.value) {
          el.parentNode?.removeChild(el)
          return
        }
        const waitUse = binding.value.toString().split(',')
        let flag = waitUse.some((item) => Number(item) === userInfo.authorityId)
        if (binding.modifiers.not) {
          flag = !flag
        }
        if (!flag) {
          el.parentNode?.removeChild(el)
        }
      }
    }
    app.directive('auth', authDirective)
  }
} satisfies Plugin
