<template>
  <div>
    <el-upload
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
      :before-upload="checkFile"
      :on-error="uploadError"
      :on-success="uploadSuccess"
      :accept="acceptedExtensions"
      :show-file-list="false"
      :data="uploadData"
      :headers="{'x-token': token}"
      multiple
      class="upload-btn"
    >
      <el-button type="primary" :icon="Upload" :loading="fullscreenLoading">普通上传</el-button>
    </el-upload>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { UploadProps } from 'element-plus'
  import { chooseMediaScene, fallbackPolicies, validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'
  import { loadUploadPolicies } from '@/api/fileUploadAndDownload'
  import { getBaseUrl } from '@/utils/format'
  import { Upload } from '@element-plus/icons-vue'
  import { useUserStore } from '@/pinia'
  import { getUploadedFile } from '@/utils/uploadResponse'

  defineOptions({
    name: 'UploadCommon'
  })

  const userStore = useUserStore()

  const token = computed(() => userStore.token)
  const policies = ref(fallbackPolicies)
  onMounted(async () => { policies.value = await loadUploadPolicies() })
  const acceptedExtensions = computed(() => [
    ...policies.value.image.extensions.filter((extension) => extension !== '.svg'),
    ...['.mp4', '.webm'].filter((extension) => policies.value.attachment.extensions.includes(extension))
  ].join(','))

  const props = withDefaults(defineProps<{ classId?: number }>(), {
    classId: 0
  })

  const emit = defineEmits<{ (_event: 'on-success', _url: string): void }>()

  const fullscreenLoading = ref(false)
  const uploadData: UploadProps['data'] = (file) => ({
    classId: props.classId,
    scene: chooseMediaScene(file) || 'image',
    visibility: 'public',
    temporary: false
  })

  const checkFile: UploadProps['beforeUpload'] = async (file) => {
    fullscreenLoading.value = true
    try {
      const scene = chooseMediaScene(file)
      if (!scene) throw new Error('普通上传仅支持图片及 MP4、WebM 视频')
      policies.value = await loadUploadPolicies()
      const policy = policies.value[scene]
      const message = validateUpload(file, policy)
      if (message) throw new Error(message)
      if (scene === 'image') await validateImageDimensions(file, policy)
      return true
    } catch (error) {
      ElMessage.error(error instanceof Error ? error.message : '媒体文件校验失败')
      fullscreenLoading.value = false
      return false
    }
  }

  const uploadSuccess: UploadProps['onSuccess'] = (response) => {
    fullscreenLoading.value = false
    const result = getUploadedFile(response)
    if (!result.ok) {
      ElMessage.error(`上传失败：${result.message}`)
      fullscreenLoading.value = false
      return
    }
    emit('on-success', result.file.url)
  }

  const uploadError: UploadProps['onError'] = () => {
    ElMessage({
      type: 'error',
      message: '上传失败'
    })
    fullscreenLoading.value = false
  }
</script>
