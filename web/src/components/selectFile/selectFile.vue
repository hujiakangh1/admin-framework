<template>
  <div>
    <el-upload
      v-model:file-list="fileList"
      multiple
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload?noSave=1`"
      :on-error="uploadError"
      :on-success="uploadSuccess"
      :on-remove="uploadRemove"
      :show-file-list="true"
      :limit="limit"
      :accept="accept"
      class="upload-btn"
      :headers="{'x-token': token}"
    >
      <el-button type="primary"> 上传文件 </el-button>
    </el-upload>
  </div>
</template>

<script setup lang="ts">
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { UploadUserFile, UploadFile, UploadProps } from 'element-plus'

  type UploadAjaxError = Parameters<NonNullable<UploadProps['onError']>>[0]
  import type { ApiResponse } from '@/types/api'
  import type { UploadFileResult } from '@/types/file'
  import { getBaseUrl } from '@/utils/format'
  import { useUserStore } from "@/pinia";

  defineOptions({
    name: 'UploadCommon'
  })

  defineProps({
    limit: {
      type: Number,
      default: 3
    },
    accept: {
      type: String,
      default: ''
    }
  })

  const userStore = useUserStore()

  const token = userStore.token

  const fullscreenLoading = ref(false)

  const model = defineModel<UploadUserFile[]>({ required: true })

  const fileList = ref<UploadUserFile[]>(model.value || [])

  const emits = defineEmits<{
    'on-success': [response: ApiResponse<UploadFileResult>]
    'on-error': [error: UploadAjaxError]
  }>()

  const uploadSuccess = (res: ApiResponse<UploadFileResult>) => {
    const { data, code } = res
    if (code !== 0) {
      ElMessage({
        type: 'error',
        message: '上传失败' + res.msg
      })
      fileList.value.pop()
      return
    }
    model.value.push({
      name: data.file.name,
      url: data.file.url
    })
    emits('on-success', res)
  }

  const uploadRemove = (file: UploadFile) => {
    const index = model.value.indexOf(file)
    if (index > -1) {
      model.value.splice(index, 1)
      fileList.value = model.value
    }
  }

  const uploadError = (err: UploadAjaxError) => {
    ElMessage({
      type: 'error',
      message: '上传失败'
    })
    fullscreenLoading.value = false
    emits('on-error', err)
  }
</script>
