<template>
  <div>
    <el-button type="primary" icon="iphone" @click="createQrCode"> 扫码上传</el-button>
  </div>

  <el-dialog
    v-model="dialogVisible" title="扫码上传" width="320px" :show-close="false"
    append-to-body :close-on-click-modal="false" draggable
  >
    <div class="m-2">
      <vue-qr :logoSrc="logoSrc"
              :size="291"
              :margin="0"
              :autoColor="true"
              :dotScale="1"
              :text="codeUrl"
              colorDark="green"
              colorLight="white"
              ref="qrcode"
      />
    </div>
    <template #footer>
      <div class="dialog-footer">
        <el-button @click="dialogVisible = false">取 消</el-button>
        <el-button type="primary" @click="onFinished">完成上传</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import logoSrc from '@/assets/logo.png'
import vueQr from 'vue-qr/src/packages/vue-qr.vue'
import { ref } from 'vue'
import { useUserStore } from '@/pinia/modules/user'
import { buildScanUploadURL } from '@/utils/scanUploadUrl'

defineOptions({
  name: 'QRCodeUpload'
})

const emit = defineEmits<{ (_event: 'on-success', _url: string): void }>()

const props = withDefaults(defineProps<{ classId?: number }>(), {
  classId: 0
})

const dialogVisible = ref(false)
const userStore = useUserStore()
const codeUrl = ref('')

const createQrCode = () => {
  const local = window.location
  codeUrl.value = buildScanUploadURL(
    local.protocol,
    local.host,
    props.classId,
    userStore.token,
    Date.now()
  )
  dialogVisible.value = true
}

const onFinished = () => {
  dialogVisible.value = false
  codeUrl.value = ''
  emit('on-success', '')
}
</script>
