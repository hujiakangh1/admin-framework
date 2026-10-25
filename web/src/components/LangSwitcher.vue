<template>
  <el-dropdown trigger="click" @command="handleChange">
    <span
      class="flex items-center gap-1 text-sm cursor-pointer px-2 py-1 hover:bg-gray-100 dark:hover:bg-gray-700 rounded"
    >
      <el-icon class="w-4 h-4"><Setting /></el-icon>
      {{ currentLang === 'zh-CN' ? '中文' : 'English' }}
    </span>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item command="zh-CN">中文</el-dropdown-item>
        <el-dropdown-item command="en">English</el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Setting } from '@element-plus/icons-vue'

const { locale } = useI18n()
const currentLang = computed(() => locale.value)

const handleChange = (lang: string) => {
  locale.value = lang
  localStorage.setItem('lang', lang)
  window.location.reload()
}

watch(locale, (newLang) => {
  localStorage.setItem('lang', newLang)
})
</script>

<style scoped></style>