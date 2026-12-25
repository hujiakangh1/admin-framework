import { nextTick, type Ref } from 'vue'
import {
  isNavigationFailure,
  NavigationFailureType,
  type NavigationFailure
} from 'vue-router'

// el-menu 点击时就切换高亮，之后只在 default-active 变化时更新。
// 先清空再写回，才能让它回到当前页面；当前页不在菜单里时则不高亮。
export const reapplyHighlight = async (active: Ref<string>): Promise<void> => {
  const current = active.value
  active.value = ''
  await nextTick()
  if (active.value === '') active.value = current
}

/** 跳转没有成功时执行 restore；被后一次点击取代的跳转不算失败。 */
export const navigateOrRestore = async (
  go: () => Promise<NavigationFailure | void | undefined>,
  restore: () => unknown
): Promise<void> => {
  let settled = false
  try {
    const failure = await go()
    settled =
      !failure || isNavigationFailure(failure, NavigationFailureType.cancelled)
  } finally {
    if (!settled) await restore()
  }
}
