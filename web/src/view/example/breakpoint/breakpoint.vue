<template>
  <div class="break-point">
    <div class="gva-table-box">
      <el-divider content-position="left">大文件上传</el-divider>
      <form id="fromCont" method="post">
        <!-- 新增按钮容器，使用 Flexbox 对齐按钮 -->
        <div class="button-container">
          <div class="fileUpload" @click="inputChange">
            <span class="takeFile">选择文件</span>
            <input
              v-show="false"
              id="file"
              ref="FileInput"
              :accept="policy.extensions.join(',')"
              :disabled="uploading || preparing"
              type="file"
              @click.stop
              @change="choseFile"
            />
          </div>
          <el-button
            :disabled="preparing || !file || (Boolean(finishedFile) && !cleanupError)"
            :loading="uploading"
            native-type="button"
            type="primary"
            class="uploadBtn"
            @click="getFile"
          >{{ uploadButtonText }}</el-button>
          <el-button v-if="finishedFile" type="primary" link :loading="downloading" @click="downloadResult">下载附件</el-button>
        </div>
      </form>
      <div class="el-upload__tip">{{ preparing ? '正在校验文件...' : `请上传不超过 ${(policy.maxSize / 1024 / 1024).toFixed(0)} MB 的文件` }}</div>
      <div class="list">
        <transition name="list" tag="p">
          <div v-if="file" class="list-item">
            <el-icon>
              <document />
            </el-icon>
            <span>{{ file.name }}</span>
            <span class="percentage">{{ percentage }}%</span>
            <el-progress
              :show-text="false"
              :text-inside="false"
              :stroke-width="2"
              :percentage="percentage"
            />
          </div>
        </transition>
      </div>
      <div class="tips">
        支持断点续传。上传后的附件为临时私有文件，仅上传者可下载；未关联业务的临时附件会自动过期。
        <div v-if="cleanupError" class="text-orange-500">附件已上传，分片清理失败：{{ cleanupError }}。可点击“重试清理”。</div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { FileRecord } from '@/types/file'
import {
  findFile, breakpointContinueFinish, removeChunk, breakpointContinue
} from '@/api/breakpoint'
import { downloadManagedFile, loadUploadPolicies } from '@/api/fileUploadAndDownload'
import { fallbackPolicies, validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'
import { uploadResumableFile } from '@/utils/breakpointUpload'

defineOptions({ name: 'BreakPoint' })

const policy = ref(fallbackPolicies.attachment)
onMounted(async () => { policy.value = (await loadUploadPolicies()).attachment })
const file = ref<File | null>(null)
const sessionId = ref('')
const percentage = ref(0)
const preparing = ref(false)
const uploading = ref(false)
const downloading = ref(false)
const finishedFile = ref<FileRecord | null>(null)
const cleanupError = ref('')
const FileInput = ref<HTMLInputElement>()
let selectionVersion = 0
let uploadController: AbortController | undefined

onBeforeUnmount(() => {
  selectionVersion++
  uploadController?.abort()
})

const uploadButtonText = computed(() => {
  if (cleanupError.value) return '重试清理'
  if (finishedFile.value) return '上传完成'
  return sessionId.value ? '继续上传' : '上传文件'
})

const choseFile = async (event: Event) => {
  if (uploading.value) return
  const input = event.target
  if (!(input instanceof HTMLInputElement) || !input.files?.length) return
  const selected = input.files[0]
  input.value = ''
  const version = ++selectionVersion
  file.value = null
  finishedFile.value = null
  sessionId.value = ''
  cleanupError.value = ''
  percentage.value = 0
  preparing.value = true
  try {
    policy.value = (await loadUploadPolicies()).attachment
    const message = validateUpload(selected, policy.value)
    if (message) throw new Error(message)
    await validateImageDimensions(selected, policy.value)
    if (version === selectionVersion) file.value = selected
  } catch (error) {
    if (version === selectionVersion) {
      ElMessage.error(error instanceof Error ? error.message : '文件校验失败')
    }
  } finally {
    if (version === selectionVersion) preparing.value = false
  }
}

const getFile = async () => {
  if (uploading.value || preparing.value) return
  if (!file.value) {
    ElMessage.warning('请先选择有效文件')
    return
  }
  uploading.value = true
  const controller = new AbortController()
  uploadController = controller
  try {
    const result = await uploadResumableFile(file.value, {
      findFile, breakpointContinue, breakpointContinueFinish, removeChunk
    }, {
      sessionId: sessionId.value,
      signal: controller.signal,
      onSession: (value) => { if (!controller.signal.aborted) sessionId.value = value },
      onProgress: (value) => { if (!controller.signal.aborted) percentage.value = value }
    })
    if (controller.signal.aborted) return
    finishedFile.value = result.file
    cleanupError.value = result.cleanupError || ''
    if (result.cleanupError) ElMessage.warning(`附件已上传，分片清理失败：${result.cleanupError}`)
    else ElMessage.success('上传成功')
  } catch (error) {
    if (!controller.signal.aborted) {
      ElMessage.error(error instanceof Error ? error.message : '上传失败，可重试继续上传')
    }
  } finally {
    if (uploadController === controller) uploading.value = false
  }
}

const downloadResult = async () => {
  const result = finishedFile.value
  const id = result?.fileId || result?.ID
  if (!result || !id) return
  downloading.value = true
  try {
    await downloadManagedFile(id, result.name)
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '下载失败')
  } finally {
    downloading.value = false
  }
}

const inputChange = () => {
  if (!uploading.value && !preparing.value) FileInput.value?.click()
}
</script>

<style lang="scss" scoped>
h3 {
  margin: 40px 0 0;
}
ul {
  list-style-type: none;
  padding: 0;
}
li {
  display: inline-block;
  margin: 0 10px;
}
a {
  color: #42b983;
}
#fromCont {
  display: inline-block;
}

.gva-table-box {
  display: block;
}

.button-container {
  display: flex;
  align-items: center;
}

.fileUpload,
.uploadBtn {
  width: 90px;
  height: 35px;
  line-height: 35px;
  font-size: 14px;
  display: inline-flex;
  justify-content: center;
  align-items: center;
  border-radius: 5px;
  cursor: pointer;
}

.fileUpload {
  padding: 0 15px;
  background-color: #007bff;
  color: #ffffff;
  font-weight: 500;
  transition: all 0.3s ease-in-out;
  margin-right: 5px;
}

.uploadBtn {
  background-color: #007bff;
  color: #fff;
  margin-left: 10px;
}

.fileUpload:hover {
  background-color: #0056b3;
}

.uploadBtn:hover {
  background-color: #0056b3;
}


.fileUpload:active,
.uploadBtn:active {
  transform: translateY(2px);
}

.fileUpload input {
  position: relative;
  font-size: 100px;
  right: 0;
  top: 0;
  opacity: 0;
  cursor: pointer;
  width: 100%;
  height: 100%;
}



.fileName {
  display: inline-block;
  vertical-align: top;
  margin: 6px 15px 0 15px;
}
.tips {
  margin-top: 30px;
  font-size: 14px;
  font-weight: 400;
  color: #606266;
}
.el-divider {
  margin: 0 0 30px 0;
}

.list {
  margin-top: 15px;
}
.list-item {
  display: block;
  margin-right: 10px;
  color: #606266;
  line-height: 25px;
  margin-bottom: 5px;
  width: 40%;
  .percentage {
    float: right;
  }
}
.list-enter-active,
.list-leave-active {
  transition: all 1s;
}
.list-enter, .list-leave-to
  /* .list-leave-active for below version 2.1.8 */ {
  opacity: 0;
  transform: translateY(-30px);
}
</style>
