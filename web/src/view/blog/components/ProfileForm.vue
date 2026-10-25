<template>
  <el-form ref="formRef" :model="form" label-width="120px">
    <el-form-item label="品牌名称">
      <el-input v-model="form.brandName" />
    </el-form-item>
    <el-form-item label="角色描述">
      <el-input v-model="form.roleDescription" />
    </el-form-item>
    <el-form-item label="主标题">
      <el-input v-model="form.heroTitle" />
    </el-form-item>
    <el-form-item label="主视觉摘要">
      <el-input v-model="form.heroSummary" :rows="3" type="textarea" />
    </el-form-item>
    <el-form-item label="头像">
      <SelectImage v-model="form.avatarUrl" file-type="image" />
    </el-form-item>
    <el-form-item label="品牌 Logo">
      <SelectImage v-model="form.brandLogoUrl" file-type="image" />
    </el-form-item>
    <el-form-item label="联系二维码">
      <SelectImage v-model="qrCodeUrl" file-type="image" />
    </el-form-item>
    <el-form-item label="能力标签">
      <div class="repeating-fields">
        <div v-for="(_, index) in form.capabilities" :key="index" class="field-row">
          <el-input v-model="form.capabilities[index]" />
          <el-button link type="danger" @click="form.capabilities.splice(index, 1)">
            删除
          </el-button>
        </div>
        <el-button @click="form.capabilities.push('')">添加能力</el-button>
      </div>
    </el-form-item>
    <el-form-item label="个人简介">
      <el-input v-model="form.biography" :rows="4" type="textarea" />
    </el-form-item>
    <el-form-item label="专业方向">
      <el-input v-model="form.professionalFocus" :rows="3" type="textarea" />
    </el-form-item>
    <el-form-item label="协作方式">
      <el-input v-model="form.collaborationApproach" :rows="3" type="textarea" />
    </el-form-item>
    <el-form-item label="联系渠道">
      <div class="repeating-fields">
        <el-alert
          :closable="false"
          show-icon
          title="未勾选“允许在公开网站展示”的联系渠道将保持私密。"
          type="warning"
        />
        <div
          v-for="(channel, index) in form.contactChannels"
          :key="index"
          class="channel-row"
        >
          <el-select v-model="channel.kind">
            <el-option label="邮箱" value="email" />
            <el-option label="二维码" value="qrCode" />
            <el-option label="外部链接" value="externalLink" />
          </el-select>
          <el-input v-model="channel.label" placeholder="标签" />
          <el-input v-model="channel.value" placeholder="值" />
          <el-checkbox v-model="channel.isPublic">
            允许在公开网站展示
          </el-checkbox>
          <el-button link type="danger" @click="form.contactChannels.splice(index, 1)">
            删除
          </el-button>
        </div>
        <el-button @click="addContactChannel">添加联系渠道</el-button>
      </div>
    </el-form-item>
    <el-form-item>
      <el-button type="primary" :loading="submitting" @click="save">
        保存站点资料
      </el-button>
    </el-form-item>
  </el-form>
</template>

<script setup lang="ts">
  import { reactive, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import SelectImage from '@/components/selectImage/selectImage.vue'
  import type {
    AdminSiteProfile,
    ContactChannel,
    SaveSiteProfilePayload
  } from '@/types/blog'

  const isSafeMediaUrl = (url: string): boolean => !url.trim().startsWith('data:')

  const props = defineProps<{
    profile?: AdminSiteProfile
    saveProfile: (_profile: SaveSiteProfilePayload) => Promise<boolean>
  }>()

  const emit = defineEmits<{ saved: [] }>()

  const emptyForm = (): SaveSiteProfilePayload => ({
    brandName: '',
    roleDescription: '',
    heroTitle: '',
    heroSummary: '',
    avatarUrl: '',
    brandLogoUrl: '',
    capabilities: [],
    biography: '',
    professionalFocus: '',
    collaborationApproach: '',
    contactChannels: []
  })

  const form = reactive<SaveSiteProfilePayload>(emptyForm())
  const qrCodeUrl = ref('')
  const submitting = ref(false)

  const assignProfile = (profile?: AdminSiteProfile) => {
    Object.assign(form, emptyForm(), profile, {
      capabilities: [...(profile?.capabilities ?? [])],
      contactChannels: (profile?.contactChannels ?? []).map((channel) => ({
        ...channel
      }))
    })
    qrCodeUrl.value =
      form.contactChannels.find((channel) => channel.kind === 'qrCode')?.value ?? ''
  }

  watch(() => props.profile, (value) => assignProfile(value), { immediate: true })

  watch(qrCodeUrl, (value) => {
    const qrCodeChannel = form.contactChannels.find(
      (channel) => channel.kind === 'qrCode'
    )
    if (qrCodeChannel) qrCodeChannel.value = value
  })

  const addContactChannel = () => {
    const channel: ContactChannel = {
      kind: 'email',
      label: '',
      value: '',
      isPublic: false
    }
    form.contactChannels.push(channel)
  }

  const synchronizeQrCodeChannel = () => {
    if (!qrCodeUrl.value) return
    const qrCodeChannel = form.contactChannels.find(
      (channel) => channel.kind === 'qrCode'
    )
    if (qrCodeChannel) {
      qrCodeChannel.value = qrCodeUrl.value
      return
    }
    form.contactChannels.push({
      kind: 'qrCode',
      label: '联系二维码',
      value: qrCodeUrl.value,
      isPublic: false
    })
  }

  const save = async () => {
    synchronizeQrCodeChannel()
    if (!isSafeMediaUrl(form.avatarUrl) || !isSafeMediaUrl(form.brandLogoUrl)) {
      ElMessage.error('头像和品牌 Logo 不能使用 data: URL')
      return
    }
    if (
      form.contactChannels.some(
        (channel) => channel.kind === 'qrCode' && !isSafeMediaUrl(channel.value)
      )
    ) {
      ElMessage.error('二维码不能使用 data: URL')
      return
    }

    submitting.value = true
    try {
      const saved = await props.saveProfile({
        ...form,
        capabilities: form.capabilities.map((item) => item.trim()).filter(Boolean),
        contactChannels: form.contactChannels.map((channel) => ({ ...channel }))
      })
      if (saved) {
        ElMessage.success('站点资料已保存')
        emit('saved')
      }
    } finally {
      submitting.value = false
    }
  }
</script>

<style scoped>
  .repeating-fields {
    display: grid;
    width: 100%;
    gap: 8px;
  }

  .field-row,
  .channel-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .channel-row :deep(.el-select) {
    width: 120px;
  }
</style>
