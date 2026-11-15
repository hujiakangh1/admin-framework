<template>
  <div>
    <el-upload
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
      :show-file-list="false"
      :on-success="handleImageSuccess"
      :on-error="handleImageError"
      :before-upload="beforeImageUpload"
      :multiple="false"
      accept="image/jpeg,image/png,image/webp"
      :data="{classId: props.classId, scene: 'image', visibility: 'public', temporary: false}"
      :headers="{'x-token': token}"
    >
      <el-button type="primary" :icon="Upload" :loading="uploading">压缩上传</el-button>
    </el-upload>
  </div>
</template>

<script setup lang="ts">
  import ImageCompress from '@/utils/image'
  import { computed, ref } from 'vue'
  import { validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'
  import { loadUploadPolicies } from '@/api/fileUploadAndDownload'
  import { ElMessage } from 'element-plus'
  import type { UploadProps } from 'element-plus'
  import { getBaseUrl } from '@/utils/format'
  import { Upload } from '@element-plus/icons-vue'
  import { useUserStore } from '@/pinia'
  import { getUploadedFile } from '@/utils/uploadResponse'

  defineOptions({
    name: 'UploadImage'
  })

  const emit = defineEmits<{ (_event: 'on-success', _url: string): void }>()
  const props = withDefaults(defineProps<{
    imageUrl?: string
    fileSize?: number
    maxWH?: number
    classId?: number
  }>(), {
    imageUrl: '',
    fileSize: 2048,
    maxWH: 1920,
    classId: 0
  })

  const userStore = useUserStore()

  const token = computed(() => userStore.token)
  const uploading = ref(false)

  const beforeImageUpload: UploadProps['beforeUpload'] = async (file) => {
    uploading.value = true
    try {
      if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) throw new Error('压缩上传仅支持 JPG、PNG、WebP 图片')
      const policy = (await loadUploadPolicies()).image
      const message = validateUpload(file, { ...policy, maxSize: Number.MAX_SAFE_INTEGER })
      if (message) throw new Error(message)
      const targetSize = Math.min(props.fileSize, policy.maxSize / 1024)
      const maxWH = Math.min(props.maxWH, policy.maxWidth || Infinity, policy.maxHeight || Infinity)
      const result = await new ImageCompress(file, targetSize, maxWH).compress()
      const resultError = validateUpload(result, policy)
      if (resultError) throw new Error(resultError)
      await validateImageDimensions(result, policy)
      return result
    } catch (error) {
      uploading.value = false
      ElMessage.error(error instanceof Error ? error.message : '图片压缩失败')
      return false
    }
  }

  const handleImageSuccess: UploadProps['onSuccess'] = (response) => {
    uploading.value = false
    const result = getUploadedFile(response)
    if (!result.ok) {
      ElMessage.error(`上传失败：${result.message}`)
      return
    }
    emit('on-success', result.file.url)
  }

  const handleImageError: UploadProps['onError'] = () => {
    uploading.value = false
    ElMessage.error('上传失败，请检查网络后重试')
  }
</script>

<style lang="scss" scoped>
  .image-uploader {
    border: 1px dashed #d9d9d9;
    width: 180px;
    border-radius: 6px;
    cursor: pointer;
    position: relative;
    overflow: hidden;
  }
  .image-uploader {
    border-color: #409eff;
  }
  .image-uploader-icon {
    font-size: 28px;
    color: #8c939d;
    width: 178px;
    height: 178px;
    line-height: 178px;
    text-align: center;
  }
  .image {
    width: 178px;
    height: 178px;
    display: block;
  }
</style>
