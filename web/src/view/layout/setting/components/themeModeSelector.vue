<template>
  <div class="flex justify-center">
    <div class="gva-theme-mode-selector">
      <div
        v-for="mode in themeModes"
        :key="mode.value"
        class="gva-theme-mode-item"
        :class="[
          modelValue === mode.value
            ? 'text-white shadow-sm transform -translate-y-0.5'
            : 'text-gray-600 dark:text-gray-400 hover:text-gray-900 dark:hover:text-gray-200 hover:bg-gray-50 dark:hover:bg-gray-700'
        ]"
        :style="modelValue === mode.value ? { backgroundColor: primaryColor } : {}"
        @click="handleModeChange(mode.value)"
      >
        <el-icon class="text-lg mb-1">
          <component :is="mode.icon" />
        </el-icon>
        <span class="text-xs font-medium">{{ mode.label }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { storeToRefs } from 'pinia'
import { Sunny, Moon, Monitor } from '@element-plus/icons-vue'
import { useAppStore } from '@/pinia'

defineOptions({
  name: 'ThemeModeSelector'
})

type ThemeMode = Parameters<ReturnType<typeof useAppStore>['toggleDarkMode']>[0]
withDefaults(defineProps<{ modelValue?: ThemeMode }>(), { modelValue: 'auto' })

const emit = defineEmits<{ 'update:modelValue': [mode: ThemeMode] }>()

const appStore = useAppStore()
const { config } = storeToRefs(appStore)

const primaryColor = computed(() => config.value.primaryColor)

const themeModes: Array<{ value: ThemeMode; label: string; icon: typeof Sunny }> = [
  {
    value: 'light',
    label: '浅色',
    icon: Sunny
  },
  {
    value: 'dark',
    label: '深色',
    icon: Moon
  },
  {
    value: 'auto',
    label: '跟随系统',
    icon: Monitor
  }
]

const handleModeChange = (mode: ThemeMode) => {
  emit('update:modelValue', mode)
}
</script>
