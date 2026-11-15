<template>
  <div class="flex justify-center w-full pt-2">
    <el-upload
        ref="uploadRef"
        class="h5-uploader"
        :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
        accept="image/jpeg,image/png,image/webp,image/gif"
        :show-file-list="false"
        :auto-upload="false"
        :headers="{ 'x-token': token }"
        :data="{classId, scene: 'image', visibility: 'public', temporary: false}"
        :on-success="handleImageSuccess"
        :on-change="handleFileChange"
        :before-upload="beforeUpload"
        :on-error="handleImageError"
    >
      <el-icon class="h5-uploader-icon"><Plus /></el-icon>
    </el-upload>
  </div>

  <div class="flex flex-col w-full h-auto p-0 pt-4">
    <!-- 左侧编辑区 -->
    <div class="flex-1 min-h-[60vh]">
      <div class="w-screen h-[calc(100vh-175px)] rounded">
        <template v-if="isCrop">
          <VueCropper
              ref="cropperRef"
              :img="imgSrc"
              mode="contain"
              outputType="png"
              :autoCrop="true"
              :autoCropWidth="cropWidth"
              :autoCropHeight="cropHeight"
              :fixedBox="false"
              :fixed="fixedRatio"
              :fixedNumber="fixedNumber"
              :centerBox="true"
              :canMoveBox="true"
              :full="false"
              :maxImgSize="windowWidth"
              :original="true"
          ></VueCropper>
        </template>
        <template v-else>
          <div class="flex justify-center items-center w-full h-[calc(100vh-175px)]">
            <el-image v-if="imgSrc" :src="imgSrc" class="max-w-full max-h-full" mode="cover" />
          </div>
        </template>
      </div>
    </div>
  </div>
  <!-- 工具栏 -->
  <div class="toolbar">
    <el-button-group v-if="isCrop">
      <el-tooltip content="向左旋转">
        <el-button @click="rotate(-90)" :icon="RefreshLeft" />
      </el-tooltip>
      <el-tooltip content="向右旋转">
        <el-button @click="rotate(90)" :icon="RefreshRight" />
      </el-tooltip>
      <el-button :icon="Plus" @click="changeScale(1)"></el-button>
      <el-button :icon="Minus" @click="changeScale(-1)"></el-button>
    </el-button-group>


    <el-switch
        size="large"
        v-model="isCrop"
        inline-prompt
        active-text="裁剪"
        inactive-text="裁剪"
    />

    <el-button type="primary" @click="handleUpload" :loading="uploading"> {{ uploading ? '上传中...' : '上 传' }}
    </el-button>
  </div>


</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { ElLoading, ElMessage } from 'element-plus'
import type { UploadInstance, UploadProps, UploadRawFile } from 'element-plus'
import { RefreshLeft, RefreshRight, Plus, Minus } from '@element-plus/icons-vue'
import 'vue-cropper/dist/index.css'
import { VueCropper } from 'vue-cropper'
import { getBaseUrl } from '@/utils/format'
import { useRouter } from 'vue-router'
import { getUploadedFile } from '@/utils/uploadResponse'
import { fallbackPolicies, validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'
import { loadUploadPolicies } from '@/api/fileUploadAndDownload'

defineOptions({
  name: 'scanUpload'
})

const classId = ref(0)
const token = ref('')
const policy = ref(fallbackPolicies.image)
const isCrop = ref(false)

const windowWidth = ref(300)

// 获取屏幕宽度
const getWindowResize = function() {
  windowWidth.value = window.innerWidth
}

// 生命周期
onMounted(() => {
  getWindowResize()
  window.addEventListener('resize', getWindowResize)
})

onUnmounted(() => window.removeEventListener('resize', getWindowResize))

const router = useRouter()
router.isReady().then(async () => {
  const query = router.currentRoute.value.query
  //console.log(query)
  classId.value = Number(Array.isArray(query.id) ? query.id[0] : query.id) || 0
  token.value = String(Array.isArray(query.token) ? query.token[0] : query.token ?? '')
  policy.value = (await loadUploadPolicies(token.value)).image
}).catch(() => {
  ElMessage.error('页面初始化失败')
})

interface CropperInstance {
  changeScale(_value: number): void
  rotateLeft(): void
  rotateRight(): void
  getCropBlob(_callback: (_blob: Blob) => void): void
}

const uploadRef = ref<UploadInstance>()
// 响应式数据
const imgSrc = ref('')
const cropperRef = ref<CropperInstance>()
const previews = ref<Record<string, never>>({})
const uploading = ref(false)

// 缩放控制
const changeScale = (value: number) => {
  cropperRef.value?.changeScale(value)
}

const fixedNumber = ref([1, 1])
const cropWidth = ref(300)
const cropHeight = ref(300)

const fixedRatio = ref(false)

// 文件处理
const handleFileChange: UploadProps['onChange'] = async (file) => {
  if (uploading.value) return
  const rawFile = file.raw
  if (!rawFile) return
  try {
    const message = validateUpload(rawFile, policy.value)
    if (message) throw new Error(message)
    await validateImageDimensions(rawFile, policy.value)
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '图片校验失败')
    uploadRef.value?.clearFiles()
    return
  }

  const loading = ElLoading.service({
    lock: true,
    text: '请稍后',
    background: 'rgba(0, 0, 0, 0.7)',
  })

  const reader = new FileReader()
  reader.onload = (event: ProgressEvent<FileReader>) => {
    loading.close()
    const result = event.target?.result
    if (typeof result !== 'string') return
    imgSrc.value = result
  }
  reader.onerror = () => { loading.close(); ElMessage.error('读取图片失败，请重试') }
  reader.onabort = () => loading.close()
  reader.readAsDataURL(rawFile)
}

const beforeUpload: UploadProps['beforeUpload'] = async (file) => {
  try {
    const message = validateUpload(file, policy.value)
    if (message) throw new Error(message)
    await validateImageDimensions(file, policy.value)
    return true
  } catch (error) {
    uploading.value = false
    ElMessage.error(error instanceof Error ? error.message : '图片校验失败')
    return false
  }
}

// 旋转控制
const rotate = (degree: number) => {
  if (degree === -90) {
    cropperRef.value?.rotateLeft()
  } else {
    cropperRef.value?.rotateRight()
  }
}

// 上传处理
const handleUpload = () => {
  if (!uploadRef.value || !imgSrc.value || (isCrop.value && !cropperRef.value)) {
    ElMessage.error('请先选择有效图片')
    return
  }
  uploading.value = true
  if(isCrop.value === false){
    uploadRef.value?.submit()
    return true
  }
  cropperRef.value?.getCropBlob((blob: Blob) => {
    try {
      const file = Object.assign(
        new File([blob], `${Date.now()}.png`, { type: blob.type }),
        { uid: Date.now() }
      ) as UploadRawFile
      uploadRef.value?.clearFiles()
      uploadRef.value?.handleStart(file)
      uploadRef.value?.submit()

    } catch (error) {
      uploading.value = false
      ElMessage.error('上传失败: ' + (error instanceof Error ? error.message : String(error)))
    }
  })
}

const handleImageSuccess: UploadProps['onSuccess'] = (response) => {
  uploading.value = false
  const result = getUploadedFile(response)
  if (result.ok) {
    imgSrc.value = ''
    uploading.value = false
    previews.value = {}
    ElMessage.success('上传成功')
    uploadRef.value?.clearFiles()
  } else ElMessage.error(`上传失败：${result.message}`)
}

const handleImageError: UploadProps['onError'] = () => {
  uploading.value = false
  ElMessage.error('上传失败，请检查网络后重试')
}

</script>

<style scoped>

/* 工具栏（固定在底部） */
.toolbar {
  @apply fixed bottom-0 m-0 rounded-none p-2.5 shadow-[0_-2px_10px_rgba(0,0,0,0.1)] z-[1000] flex justify-between w-screen bg-slate-900;

  /* 按钮组适配 */
  .el-button-group {
    @apply flex gap-2;

    .el-button {
      @apply p-2 w-10;
    }
  }
}

:deep(.vue-cropper) {
  @apply bg-transparent;
}

</style>

<style>
.h5-uploader .el-upload {
  @apply rounded cursor-pointer relative overflow-hidden;
  border: 1px dashed var(--el-border-color);
  border-radius: 6px;
  transition: var(--el-transition-duration-fast);
}

.h5-uploader .el-upload:hover {
  border-color: var(--el-color-primary);
}

.el-icon.h5-uploader-icon {
  @apply text-2xl text-gray-500 w-32 h-32 text-center;
}
</style>
