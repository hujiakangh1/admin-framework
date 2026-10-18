<template>
  <error-preview v-if="showError" :error-data="errorInfo" @close="handleClose" @confirm="handleConfirm" />
</template>

<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import { emitter } from '@/utils/bus'
import ErrorPreview, { type ErrorData } from '@/components/errorPreview/index.vue'

const showError = ref(false)
const errorInfo = ref<ErrorData | null>(null)
let cb: ErrorData['fn'] | null = null

const showErrorDialog = (event: unknown) => {
  const data = event as ErrorData
  // 这玩意同时只允许存在一个
  if(showError.value) return

  errorInfo.value = data
  showError.value = true
  cb = data?.fn || null
}

const handleClose = () => {
  showError.value = false
  errorInfo.value = null
  cb = null
}

const handleConfirm = (code: string | number | undefined) => {
  cb && cb(code)
  handleClose()
}

emitter.on('show-error', showErrorDialog)

onUnmounted(() => {
  emitter.off('show-error', showErrorDialog)
})
</script>
