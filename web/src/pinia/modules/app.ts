import { defineStore } from 'pinia'
import { reactive, ref, watchEffect } from 'vue'
import { useDark, usePreferredDark } from '@vueuse/core'
import { setBodyPrimaryColor } from '@/utils/format'

type DarkMode = 'auto' | 'dark' | 'light'
type Device = 'mobile' | 'desktop' | ''

interface AppConfig {
  weakness: boolean
  grey: boolean
  primaryColor: string
  showTabs: boolean
  darkMode: DarkMode
  layout_side_width: number
  layout_side_collapsed_width: number
  layout_side_item_height: number
  show_watermark: boolean
  side_mode: string
  transition_type: string
  global_size: string
}

const baseConfig: AppConfig = {
  weakness: false,
  grey: false,
  primaryColor: '#3b82f6',
  showTabs: true,
  darkMode: 'auto',
  layout_side_width: 256,
  layout_side_collapsed_width: 80,
  layout_side_item_height: 48,
  show_watermark: true,
  side_mode: 'normal',
  transition_type: 'slide',
  global_size: 'default'
}

export const useAppStore = defineStore('app', () => {
  const device = ref<Device>('')
  const drawerSize = ref('')
  const operateMinWith = ref('240')
  const config = reactive<AppConfig>({ ...baseConfig })
  const isDark = useDark({
    selector: 'html',
    attribute: 'class',
    valueDark: 'dark',
    valueLight: 'light'
  })
  const preferredDark = usePreferredDark()

  const toggleTheme = (darkMode: boolean) => {
    isDark.value = darkMode
  }
  const toggleWeakness = (value: boolean) => {
    config.weakness = value
  }
  const toggleGrey = (value: boolean) => {
    config.grey = value
  }
  const togglePrimaryColor = (value: string) => {
    config.primaryColor = value
  }
  const toggleTabs = (value: boolean) => {
    config.showTabs = value
  }
  const toggleDevice = (value: Device) => {
    if (value === 'mobile') {
      drawerSize.value = '100%'
      operateMinWith.value = '80'
    } else {
      drawerSize.value = '800'
      operateMinWith.value = '240'
    }
    device.value = value
  }
  const toggleDarkMode = (value: DarkMode) => {
    config.darkMode = value
  }
  const toggleConfigSideWidth = (value: number) => {
    config.layout_side_width = value
  }
  const toggleConfigSideCollapsedWidth = (value: number) => {
    config.layout_side_collapsed_width = value
  }
  const toggleConfigSideItemHeight = (value: number) => {
    config.layout_side_item_height = value
  }
  const toggleConfigWatermark = (value: boolean) => {
    config.show_watermark = value
  }
  const toggleSideMode = (value: string) => {
    config.side_mode = value
  }
  const toggleTransition = (value: string) => {
    config.transition_type = value
  }
  const toggleGlobalSize = (value: string) => {
    config.global_size = value
  }
  const resetConfig = () => {
    Object.assign(config, baseConfig)
  }

  watchEffect(() => {
    isDark.value =
      config.darkMode === 'auto'
        ? preferredDark.value
        : config.darkMode === 'dark'
  })
  watchEffect(() => {
    document.documentElement.classList.toggle('html-weakenss', config.weakness)
    document.documentElement.classList.toggle('html-grey', config.grey)
  })
  watchEffect(() => {
    setBodyPrimaryColor(config.primaryColor, isDark.value ? 'dark' : 'light')
  })

  return {
    isDark,
    device,
    drawerSize,
    operateMinWith,
    config,
    toggleTheme,
    toggleDevice,
    toggleWeakness,
    toggleGrey,
    togglePrimaryColor,
    toggleTabs,
    toggleDarkMode,
    toggleConfigSideWidth,
    toggleConfigSideCollapsedWidth,
    toggleConfigSideItemHeight,
    toggleConfigWatermark,
    toggleSideMode,
    toggleTransition,
    resetConfig,
    toggleGlobalSize
  }
})
