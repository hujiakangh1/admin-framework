<template>
  <div
    class="bg-gray-50 text-slate-700 dark:text-slate-500 dark:bg-slate-800 w-screen h-screen"
  >
    <el-empty v-if="apiDocsBlocked" description="生产环境未开放 API 文档，请在开发环境查看。" />
    <iframe
        v-else-if="reloadFlag"
        id="gva-base-load-dom"
        class="gva-body-h bg-gray-50 dark:bg-slate-800 w-full border-t border-gray-200 dark:border-slate-700"
        :src="url"
    ></iframe>
  </div>
</template>

<script setup lang="ts">
  import useResponsive from '@/hooks/responsive'
  import { emitter } from '@/utils/bus'
  import { ref, onMounted, onUnmounted, nextTick, reactive, watchEffect, computed } from 'vue'
  import { useRouter, useRoute } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import { useAppStore } from '@/pinia'
  import { storeToRefs } from 'pinia'
  import { apiDocsEnabled, isApiDocsUrl } from '@/utils/doc'
  const appStore = useAppStore()
  const { isDark } = storeToRefs(appStore)


  defineOptions({
    name: 'GvaLayoutIframe'
  })

  useResponsive(true)
  const font = reactive({
    color: 'rgba(0, 0, 0, .15)'
  })

  watchEffect(() => {
    font.color = isDark.value ? 'rgba(255,255,255, .15)' : 'rgba(0, 0, 0, .15)'
  })

  const router = useRouter()
  const route = useRoute()

  const url = computed(() => (route.query.url ? String(route.query.url) : '/swagger/index.html'))
  const apiDocsBlocked = computed(() => !apiDocsEnabled && isApiDocsUrl(url.value))

  onMounted(() => {
    // 挂载一些通用的事件
    emitter.on('reload', reload)
    if (userStore.loadingInstance) {
      userStore.loadingInstance.close()
    }
  })

  const userStore = useUserStore()

  const reloadFlag = ref(true)
  let reloadTimer: number | null = null
  const reload = async () => {
    if (reloadTimer) {
      window.clearTimeout(reloadTimer)
    }
    reloadTimer = window.setTimeout(async () => {
      if (route.meta.keepAlive) {
        reloadFlag.value = false
        await nextTick()
        reloadFlag.value = true
      } else {
        const title = route.meta.title
        router.push({ name: 'Reload', params: { title } })
      }
    }, 400)
  }
  onUnmounted(() => {
    emitter.off('reload', reload)
    if (reloadTimer !== null) window.clearTimeout(reloadTimer)
  })
</script>

<style lang="scss"></style>
