<template>
  <el-upload
      ref="uploadRef"
      :action="`${getBaseUrl()}/fileUploadAndDownload/upload`"
      accept="image/jpeg,image/png,image/webp,image/gif"
      :show-file-list="false"
      :auto-upload="false"
      :data="{classId: props.classId, scene: 'image', visibility: 'public', temporary: false}"
      :before-upload="beforeUpload"
      :on-success="handleImageSuccess"
      :on-error="handleImageError"
      :on-change="handleFileChange"
      :headers="{'x-token': token}"
  >
    <el-button type="primary" icon="crop"> 裁剪上传</el-button>
  </el-upload>

  <el-dialog
    v-model="dialogVisible" title="图片裁剪" width="1200px" append-to-body
    @close="dialogVisible = false" :close-on-click-modal="false" draggable
  >
    <div class="flex gap-[30px] h-[600px]">
      <!-- 左侧编辑区 -->
      <div class="flex flex-col flex-1">
        <div class="flex-1 bg-[#f8f8f8] rounded-lg overflow-hidden">
          <VueCropper
              ref="cropperRef"
              :img="imgSrc"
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
              :maxImgSize="1200"
              :original="true"
              @realTime="handleRealTime"
          ></VueCropper>
        </div>

        <!-- 工具栏 -->
        <div class="mt-[20px] flex items-center p-[10px] bg-white rounded-lg shadow-[0_2px_12px_rgba(0,0,0,0.1)]">
          <el-button-group>
            <el-tooltip content="向左旋转">
              <el-button @click="rotate(-90)" :icon="RefreshLeft" />
            </el-tooltip>
            <el-tooltip content="向右旋转">
              <el-button @click="rotate(90)" :icon="RefreshRight" />
            </el-tooltip>
            <el-button :icon="Plus" @click="changeScale(1)"></el-button>
            <el-button :icon="Minus" @click="changeScale(-1)"></el-button>
          </el-button-group>


          <el-select v-model="currentRatio" placeholder="选择比例" class="w-32 ml-4" @change="onCurrentRatio">
            <el-option v-for="(item, index) in ratioOptions" :key="index" :label="item.label" :value="index" />
          </el-select>
        </div>
      </div>

      <!-- 右侧预览区 -->
      <div class="w-[340px]">
        <div class="bg-white p-5 rounded-lg shadow-[0_2px_12px_rgba(0,0,0,0.1)]">
          <div class="mb-[15px] text-gray-600">裁剪预览</div>
          <div class="bg-white p-5 rounded-lg shadow-[0_2px_12px_rgba(0,0,0,0.1)]"
               :style="{'width': previews.w + 'px', 'height': previews.h + 'px'}"
          >
            <div class="w-full h-full relative overflow-hidden">
              <img
                :src="previews.url" :style="previews.img" alt=""
                class="max-w-none absolute transition-all duration-300 ease-in-out image-render-pixelated origin-[0_0]"
              />
            </div>
          </div>
        </div>
      </div>
    </div>
    <template #footer>
      <div class="dialog-footer">
        <el-button @click="dialogVisible = false">取 消</el-button>
        <el-button type="primary" @click="handleUpload" :loading="uploading"> {{ uploading ? '上传中...' : '上 传' }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { ElMessage } from 'element-plus'
import type { UploadInstance, UploadProps, UploadRawFile } from 'element-plus'
import { RefreshLeft, RefreshRight, Plus, Minus } from '@element-plus/icons-vue'
import 'vue-cropper/dist/index.css'
import { VueCropper } from 'vue-cropper'
import { getBaseUrl } from '@/utils/format'
import { useUserStore } from '@/pinia'
import { getUploadedFile } from '@/utils/uploadResponse'
import { validateUpload, validateImageDimensions } from '@/utils/uploadPolicy'
import { loadUploadPolicies } from '@/api/fileUploadAndDownload'

defineOptions({
  name: 'CropperImage'
})

interface CropperInstance {
  changeScale(_value: number): void
  rotateLeft(): void
  rotateRight(): void
  getCropBlob(_callback: (_blob: Blob) => void): void
}

interface CropPreview {
  w: number
  h: number
  url: string
  img: Record<string, string>
}

const emit = defineEmits<{ (_event: 'on-success', _url: string): void }>()

const props = withDefaults(defineProps<{ classId?: number }>(), {
  classId: 0
})

const userStore = useUserStore()
const token = computed(() => userStore.token)
const uploadRef = ref<UploadInstance>()
// 响应式数据
const dialogVisible = ref(false)
const imgSrc = ref('')
const cropperRef = ref<CropperInstance>()
const previews = ref<CropPreview>({ w: 0, h: 0, url: '', img: {} })
const uploading = ref(false)
let cropTimer: ReturnType<typeof setTimeout> | undefined
onBeforeUnmount(() => clearTimeout(cropTimer))

// 缩放控制
const changeScale = (value: number) => {
  cropperRef.value?.changeScale(value)
}

// 比例预设
const ratioOptions = ref([
  { label: '1:1', value: [1, 1] },
  { label: '16:9', value: [16, 9] },
  { label: '9:16', value: [9, 16] },
  { label: '4:3', value: [4, 3] },
  { label: '自由比例', value: [] }
])

const fixedNumber = ref([1, 1])
const cropWidth = ref(300)
const cropHeight = ref(300)

const fixedRatio = ref(false)
const currentRatio = ref(4)
const onCurrentRatio = () => {
  fixedNumber.value = ratioOptions.value[currentRatio.value].value
  switch (currentRatio.value) {
    case 0:
      cropWidth.value = 300
      cropHeight.value = 300
      fixedRatio.value = true
      break
    case 1:
      cropWidth.value = 300
      cropHeight.value = 300 * 9 / 16
      fixedRatio.value = true
      break
    case 2:
      cropWidth.value = 300 * 9 / 16
      cropHeight.value = 300
      fixedRatio.value = true
      break
    case 3:
      cropWidth.value = 300
      cropHeight.value = 300 * 3 / 4
      fixedRatio.value = true
      break
    default:
      cropWidth.value = 300
      cropHeight.value = 300
      fixedRatio.value = false
  }
}

// 文件处理
const handleFileChange: UploadProps['onChange'] = async (file) => {
  if (uploading.value) return
  const rawFile = file.raw
  if (!rawFile) return
  try {
    const policy = (await loadUploadPolicies()).image
    const message = validateUpload(rawFile, policy)
    if (message) throw new Error(message)
    await validateImageDimensions(rawFile, policy)
  } catch (error) {
    uploadRef.value?.clearFiles()
    ElMessage.error(error instanceof Error ? error.message : '图片校验失败')
    return
  }

  const reader = new FileReader()
  reader.onload = (event: ProgressEvent<FileReader>) => {
    const result = event.target?.result
    if (typeof result !== 'string') return
    imgSrc.value = result
    dialogVisible.value = true
  }
  reader.onerror = () => ElMessage.error('读取图片失败，请重试')
  reader.readAsDataURL(rawFile)
}

const beforeUpload: UploadProps['beforeUpload'] = async (file) => {
  try {
    const policy = (await loadUploadPolicies()).image
    const message = validateUpload(file, policy)
    if (message) throw new Error(message)
    await validateImageDimensions(file, policy)
    return true
  } catch (error) {
    uploading.value = false
    ElMessage.error(error instanceof Error ? error.message : '裁剪图片校验失败')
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

// 实时预览
const handleRealTime = (data: CropPreview) => {
  previews.value = data
  //console.log(data)
}

// 上传处理
const handleUpload = () => {
  uploading.value = true
  if (!cropperRef.value || !uploadRef.value) {
    uploading.value = false
    ElMessage.error('图片裁剪器尚未准备完成，请稍后重试')
    return
  }
  cropTimer = setTimeout(() => {
    uploading.value = false
    ElMessage.error('图片裁剪超时，请重试')
  }, 15000)
  try {
    cropperRef.value.getCropBlob((blob: Blob) => {
      clearTimeout(cropTimer)
      if (!uploading.value) return
      try {
      const file = Object.assign(
        new File([blob], `${Date.now()}.${blob.type === 'image/png' ? 'png' : 'jpg'}`, { type: blob.type }),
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
  } catch (error) {
    clearTimeout(cropTimer)
    uploading.value = false
    ElMessage.error(error instanceof Error ? error.message : '图片裁剪失败')
  }
}

const handleImageSuccess: UploadProps['onSuccess'] = (response) => {
  const result = getUploadedFile(response)
  if (!result.ok) {
    uploading.value = false
    ElMessage.error(`上传失败：${result.message}`)
    return
  }
  uploading.value = false
  dialogVisible.value = false
  previews.value = { w: 0, h: 0, url: '', img: {} }
  ElMessage.success('上传成功')
  emit('on-success', result.file.url)
}

const handleImageError: UploadProps['onError'] = () => {
  uploading.value = false
  ElMessage.error('上传失败，请检查网络后重试')
}

</script>

<style scoped>
:deep(.vue-cropper) {
  background: transparent;
}
</style>
