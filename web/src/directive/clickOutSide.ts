import type { App, ObjectDirective, Plugin } from 'vue'

type OutsideEvent = MouseEvent | TouchEvent
type OutsideHandler = (_event: OutsideEvent) => void

interface OutsideOptions {
  handler: OutsideHandler
  exclude?: readonly (Node | null | undefined)[]
  capture?: boolean
}

type OutsideBinding = OutsideHandler | OutsideOptions | null | undefined

type OutsideElement = HTMLElement & {
  __clickOutsideHandler__?: OutsideHandler
}

export default {
  install: (app: App) => {
    const clickOutside: ObjectDirective<OutsideElement, OutsideBinding> = {
      mounted(el, binding) {
        const handler: OutsideHandler = (event) => {
          const target = event.target
          // 如果绑定的元素包含事件目标，或元素已经被移除，则不触发
          if (target instanceof Node && (el.contains(target) || target === el)) {
            return
          }
          // 支持函数或对象 { handler: fn, exclude: [el1, el2], capture: true }
          const value = binding.value
          if (value && typeof value === 'object') {
            if (
              target instanceof Node &&
              value.exclude?.some((excluded) => excluded?.contains(target))
            ) {
              return
            }
            if (typeof value.handler === 'function') value.handler(event)
          } else if (typeof value === 'function') {
            value(event)
          }
        }

        // 存到 el 上，便于解绑
        el.__clickOutsideHandler__ = handler

        // 延迟注册，避免 mounted 时触发（比如当点击就是触发绑定动作时）
        setTimeout(() => {
          document.addEventListener('mousedown', handler)
          document.addEventListener('touchstart', handler)
        }, 0)
      },
      unmounted(el) {
        const handler = el.__clickOutsideHandler__
        if (handler) {
          document.removeEventListener('mousedown', handler)
          document.removeEventListener('touchstart', handler)
          delete el.__clickOutsideHandler__
        }
      }
    }
    app.directive('click-outside', clickOutside)
  }
} satisfies Plugin
