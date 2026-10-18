<template>
  <div class="flex items-center mx-4 gap-4">
    <el-tooltip effect="dark" content="搜索" placement="bottom">
      <span class="w-8 h-8 p-2 rounded-full flex items-center justify-center shadow border border-gray-200 dark:border-gray-600 cursor-pointer border-solid">
        <el-icon @click="handleCommand">
          <Search />
        </el-icon>
      </span>
    </el-tooltip>

    <el-tooltip effect="dark" content="系统设置" placement="bottom">
      <span class="w-8 h-8 p-2 rounded-full flex items-center justify-center shadow border border-gray-200 dark:border-gray-600 cursor-pointer border-solid">
        <el-icon @click="toggleSetting">
          <Setting />
        </el-icon>
      </span>
    </el-tooltip>

    <el-tooltip effect="dark" content="刷新" placement="bottom">
      <span class="w-8 h-8 p-2 rounded-full flex items-center justify-center shadow border border-gray-200 dark:border-gray-600 cursor-pointer border-solid">
        <el-icon
          :class="showRefreshAnmite ? 'animate-spin' : ''"
          @click="toggleRefresh"
        >
          <Refresh />
        </el-icon>
      </span>
    </el-tooltip>

    <el-tooltip effect="dark" content="切换主题" placement="bottom">
      <span class="w-8 h-8 p-2 rounded-full flex items-center justify-center shadow border border-gray-200 dark:border-gray-600 cursor-pointer border-solid">
        <el-icon
          v-if="appStore.isDark"
          @click="appStore.toggleTheme(false)"
        >
          <Sunny />
        </el-icon>
        <el-icon
          v-else
          @click="appStore.toggleTheme(true)"
        >
          <Moon />
        </el-icon>
      </span>
    </el-tooltip>

    <gva-setting v-model:drawer="showSettingDrawer" />
    <command-menu ref="command" />
  </div>
</template>

<script setup lang="ts">
  import { onUnmounted, ref } from 'vue'
  import { useAppStore } from '@/pinia'
  import GvaSetting from '@/view/layout/setting/index.vue'
  import { emitter } from '@/utils/bus'
  import CommandMenu from '@/components/commandMenu/index.vue'

  const appStore = useAppStore()
  const showSettingDrawer = ref(false)
  const showRefreshAnmite = ref(false)
  const command = ref<InstanceType<typeof CommandMenu>>()
  const refreshTimers = new Set<ReturnType<typeof setTimeout>>()

  const toggleRefresh = () => {
    showRefreshAnmite.value = true
    emitter.emit('reload')
    const timer = setTimeout(() => {
      showRefreshAnmite.value = false
      refreshTimers.delete(timer)
    }, 1000)
    refreshTimers.add(timer)
  }

  const toggleSetting = () => {
    showSettingDrawer.value = true
  }

  const handleCommand = () => {
    command.value?.open()
  }

  const handleKeyDown = (e: KeyboardEvent) => {
    if (e.ctrlKey && e.key === 'k') {
      e.preventDefault()
      handleCommand()
    }
  }

  window.addEventListener('keydown', handleKeyDown)

  onUnmounted(() => {
    window.removeEventListener('keydown', handleKeyDown)
    refreshTimers.forEach(clearTimeout)
  })
</script>

<style scoped lang="scss"></style>
