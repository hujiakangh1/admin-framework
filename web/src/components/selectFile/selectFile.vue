<template>
  <div>
    <el-upload
      v-model:file-list="fileList"
      multiple
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
      :data="{ scene: 'attachment', visibility, temporary: true }"
      :before-upload="beforeUpload"
      :before-remove="beforeRemove"
      :on-error="uploadError"
      :on-success="uploadSuccess"
      :on-remove="uploadRemove"
      :on-preview="downloadAttachment"
      :on-exceed="() => ElMessage.warning(`最多上传 ${limit} 个附件`)"
      :show-file-list="true"
      :limit="limit"
      :accept="accept || policy.extensions.join(',')"
      class="upload-btn"
      :headers="{ 'x-token': token }"
    >
      <el-button type="primary">上传文件</el-button>
      <template #tip>
        <div class="el-upload__tip">{{ visibility === 'private' ? '私有附件仅上传者可下载' : '附件对可查看该记录的用户公开' }}，单个文件不超过 {{ (policy.maxSize / 1024 / 1024).toFixed(0) }} MB</div>
      </template>
    </el-upload>
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { UploadProps } from 'element-plus'
  import type { ApiResponse } from '@/types/api'
  import type { UploadFileResult } from '@/types/file'
  import { getBaseUrl } from '@/utils/format'
  import { getUrl } from '@/utils/image'
  import { useUserStore } from '@/pinia'
  import { downloadManagedFile, loadUploadPolicies, releaseFiles } from '@/api/fileUploadAndDownload'
  import { getUploadedFile } from '@/utils/uploadResponse'
  import { completeUpload, removeUpload, resolveAttachmentDownload, type ManagedAttachment } from '@/utils/managedAttachments'
  import { fallbackPolicies, validateUpload } from '@/utils/uploadPolicy'

  defineOptions({ name: 'UploadCommon' })
  // Private files can only be downloaded by their uploader; use 'public' for
  // attachments other users must read (e.g. announcements).
  withDefaults(
    defineProps<{ limit?: number; accept?: string; visibility?: 'public' | 'private' }>(),
    { limit: 3, accept: '', visibility: 'private' }
  )
  type UploadAjaxError = Parameters<NonNullable<UploadProps['onError']>>[0]
  const emits = defineEmits<{
    'on-success': [response: ApiResponse<UploadFileResult>]
    'on-error': [error: UploadAjaxError]
  }>()
  const userStore = useUserStore()
  const token = computed(() => userStore.token)
  const policy = ref(fallbackPolicies.attachment)
  onMounted(async () => { policy.value = (await loadUploadPolicies()).attachment })
  const model = defineModel<ManagedAttachment[]>({ required: true })
  let nextUid = -1
  const fileList = ref<ManagedAttachment[]>([])
  watch(model, (files) => {
    const completed = (files || []).map((file) => ({ ...file, uid: file.uid ?? nextUid-- }))
    const pending = fileList.value.filter((file) => file.status === 'ready' || file.status === 'uploading')
    fileList.value = [...completed, ...pending.filter((file) => !completed.some((entry) => entry.uid === file.uid))]
  }, { immediate: true, deep: true })

  const syncModel = () => {
    model.value = fileList.value.filter((file) => file.url && file.status !== 'ready' && file.status !== 'uploading')
  }

  const beforeUpload: UploadProps['beforeUpload'] = async (file) => {
    try {
      policy.value = (await loadUploadPolicies()).attachment
      const message = validateUpload(file, policy.value)
      if (message) throw new Error(message)
      return true
    } catch (error) {
      fileList.value = removeUpload(fileList.value, file.uid)
      ElMessage.error(error instanceof Error ? error.message : '文件校验失败')
      return false
    }
  }

  const uploadSuccess: UploadProps['onSuccess'] = async (response, upload) => {
    const result = getUploadedFile(response)
    if (!result.ok) {
      fileList.value = removeUpload(fileList.value, upload.uid)
      ElMessage.error(`上传失败：${result.message}`)
      return
    }
    const fileId = result.file.fileId || result.file.ID
    if (!fileId) {
      fileList.value = removeUpload(fileList.value, upload.uid)
      ElMessage.error('上传响应缺少附件标识，请重试')
      return
    }
    if (!fileList.value.some((file) => file.uid === upload.uid)) {
      await releaseFiles([fileId]).catch(() => ElMessage.warning('临时附件清理失败，请稍后重试'))
      return
    }
    fileList.value = completeUpload(fileList.value, upload.uid, { ...result.file, status: result.file.status || 'temporary' })
    syncModel()
    emits('on-success', response)
  }

  const beforeRemove: UploadProps['beforeRemove'] = async (upload) => {
    const file = fileList.value.find((entry) => entry.uid === upload.uid)
    if (file?.fileId && file.fileStatus === 'temporary') {
      try {
        const response = await releaseFiles([file.fileId])
        if (response.code !== 0) throw new Error(response.msg || '临时附件清理失败')
      } catch (error) {
        ElMessage.error(error instanceof Error ? error.message : '临时附件清理失败，请重试')
        return false
      }
    }
    return true
  }

  const uploadRemove: UploadProps['onRemove'] = (file) => {
    fileList.value = removeUpload(fileList.value, file.uid)
    syncModel()
  }

  const uploadError: UploadProps['onError'] = (error, file) => {
    fileList.value = removeUpload(fileList.value, file.uid)
    ElMessage.error('上传失败，请检查网络后重试')
    emits('on-error', error)
  }

  const downloadAttachment: UploadProps['onPreview'] = async (upload) => {
    const file = fileList.value.find((entry) => entry.uid === upload.uid)
    if (!file?.url) return
    try {
      const download = resolveAttachmentDownload({ ...file, url: file.url })
      if (download.kind === 'private') {
        await downloadManagedFile(download.fileId, file.name)
      } else {
        const link = document.createElement('a')
        link.href = getUrl(file.url)
        link.download = file.name
        link.rel = 'noopener'
        link.click()
      }
    } catch (error) {
      ElMessage.error(error instanceof Error ? error.message : '附件下载失败')
    }
  }
</script>
