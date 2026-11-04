<template>
  <div>
    <el-upload
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
      :show-file-list="false"
      :on-success="handleImageSuccess"
      :on-error="handleImageError"
      :before-upload="beforeImageUpload"
      :multiple="false"
      :data="{'classId': props.classId}"
      :headers="{'x-token': token}"
    >
      <el-button type="primary" :icon="Upload">压缩上传</el-button>
    </el-upload>
  </div>
</template>

<script setup lang="ts">
  import ImageCompress from '@/utils/image'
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

  const token = userStore.token

  const beforeImageUpload: UploadProps['beforeUpload'] = (file) => {
    const isJPG = file.type?.toLowerCase() === 'image/jpeg'
    const isPng = file.type?.toLowerCase() === 'image/png'
    if (!isJPG && !isPng) {
      ElMessage.error('上传头像图片只能是 jpg或png 格式!')
      return false
    }

    const isRightSize = file.size / 1024 < props.fileSize
    if (!isRightSize) {
      // 压缩
      const compress = new ImageCompress(file, props.fileSize, props.maxWH)
      return compress.compress()
    }
    return isRightSize
  }

  const handleImageSuccess: UploadProps['onSuccess'] = (response) => {
    const result = getUploadedFile(response)
    if (!result.ok) {
      ElMessage.error(`上传失败：${result.message}`)
      return
    }
    emit('on-success', result.file.url)
  }

  const handleImageError: UploadProps['onError'] = () => {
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
