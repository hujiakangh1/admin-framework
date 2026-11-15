<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { updateSiteProfile } from '@/api/blog/admin'
  import type { AdminSiteProfile } from '@/types/blog'
  import { profilePayload } from './editor'
  import { usePublicProfile } from '@/composables/usePublicProfile'
  import ContactPanel from '@/components/public/ContactPanel.vue'
  import BlogImagePicker from './BlogImagePicker.vue'
  import CertificationEditor from './CertificationEditor.vue'
  import CertificationGallery from '@/components/public/CertificationGallery.vue'
  import { publicCertifications } from '@/utils/certifications'
  const props = defineProps<{ profile: AdminSiteProfile }>()
  const emit = defineEmits<{ saved: [profile: AdminSiteProfile] }>()
  const form = reactive(profilePayload())
  const saving = ref(false)
  const error = ref('')
  const preview = ref(false)
  const previewCertifications = ref(false)
  const { load: refreshPublic } = usePublicProfile()
  const textFields = [
    { key: 'brandName', label: '品牌名称' },
    { key: 'roleDescription', label: '职业定位' },
    { key: 'heroTitle', label: '首页主标题' },
    { key: 'heroSummary', label: '首页简介' },
    { key: 'biography', label: '个人经历' },
    { key: 'professionalFocus', label: '专业方向' },
    { key: 'collaborationApproach', label: '协作方式' }
  ] as const
  watch(
    () => props.profile,
    (value) => {
      Object.assign(form, profilePayload(value))
    },
    { immediate: true }
  )
  const previewProfile = computed(() => form)
  async function save() {
    if (saving.value) return
    saving.value = true
    error.value = ''
    try {
      const response = await updateSiteProfile(profilePayload(form))
      if (response.code === 0) {
        emit('saved', response.data)
        ElMessage.success('站点资料已保存')
        void refreshPublic(true)
      } else error.value = response.msg || '保存失败'
    } catch {
      error.value = '保存失败，请检查网络后重试'
    } finally {
      saving.value = false
    }
  }
</script>
<template>
  <div>
    <el-alert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
    /><el-alert
      title="保存后公开资料立即更新。联系方式和认证仅在勾选「允许在公开网站展示」后公开。"
      type="info"
      :closable="false"
    /><el-form label-position="top" :disabled="saving"
      ><div class="blog-form-grid">
        <el-form-item
          v-for="field in textFields"
          :key="field.key"
          :label="field.label"
          :class="{
            'blog-full-row': [
              'biography',
              'professionalFocus',
              'collaborationApproach'
            ].includes(field.key)
          }"
          ><el-input
            v-model="form[field.key]"
            :type="
              ['brandName', 'roleDescription', 'heroTitle'].includes(field.key)
                ? 'text'
                : 'textarea'
            "
            :rows="4"
            :maxlength="
              field.key === 'brandName'
                ? 200
                : ['roleDescription', 'heroTitle'].includes(field.key)
                ? 300
                : field.key === 'heroSummary'
                ? 5000
                : 100000
            " /></el-form-item
        ><el-form-item label="个人头像"
          ><BlogImagePicker v-model="form.avatarUrl" /></el-form-item
        ><el-form-item label="品牌标志"
          ><BlogImagePicker v-model="form.brandLogoUrl"
        /></el-form-item>
      </div>
      <el-form-item label="能力概览（首页展示前四项）"
        ><div class="blog-repeat-list">
          <div
            v-for="(_, index) in form.capabilities"
            :key="index"
            class="blog-repeat-row"
          >
            <el-input
              v-model="form.capabilities[index]"
              maxlength="300"
            /><el-button
              type="danger"
              link
              @click="form.capabilities.splice(index, 1)"
              >移除</el-button
            >
          </div>
          <el-button
            :disabled="form.capabilities.length >= 20"
            @click="form.capabilities.push('')"
            >添加能力</el-button
          >
        </div></el-form-item
      >
      <CertificationEditor v-model="form.certifications" />
      <h2>联系渠道</h2>
      <p class="blog-editor-note">未勾选的渠道保留在后台，不会返回给访客。</p>
      <div
        v-for="(channel, index) in form.contactChannels"
        :key="index"
        class="blog-contact-editor"
      >
        <div class="blog-form-grid">
          <el-form-item label="渠道类型"
            ><el-select v-model="channel.kind" @change="channel.value = ''"
              ><el-option label="邮箱" value="email" /><el-option
                label="二维码"
                value="qrCode" /><el-option
                label="外部链接（HTTPS）"
                value="externalLink" /></el-select></el-form-item
          ><el-form-item label="显示名称"
            ><el-input v-model="channel.label" maxlength="200"
          /></el-form-item>
        </div>
        <el-form-item label="渠道内容"
          ><BlogImagePicker
            v-if="channel.kind === 'qrCode'"
            v-model="channel.value" /><el-input
            v-else
            v-model="channel.value"
            :placeholder="channel.kind === 'email' ? '邮箱地址' : 'https://…'"
            maxlength="1024" /></el-form-item
        ><el-checkbox v-model="channel.isPublic">允许在公开网站展示</el-checkbox
        ><el-button
          type="danger"
          link
          @click="form.contactChannels.splice(index, 1)"
          >移除渠道</el-button
        >
      </div>
      <el-button
        :disabled="form.contactChannels.length >= 10"
        @click="
          form.contactChannels.push({
            kind: 'email',
            label: '',
            value: '',
            isPublic: false
          })
        "
        >添加联系渠道</el-button
      >
      <div class="blog-profile-actions">
        <el-button @click="previewCertifications = !previewCertifications">{{
          previewCertifications ? '收起认证预览' : '预览公开认证'
        }}</el-button>
        <el-button @click="preview = !preview">{{
          preview ? '收起公开预览' : '预览公开联系方式'
        }}</el-button
        ><el-button type="primary" :loading="saving" @click="save"
          >保存站点资料</el-button
        >
      </div></el-form
    >
    <div
      v-if="previewCertifications"
      class="public-portal blog-certification-preview"
    >
      <h2>公开认证预览</h2>
      <CertificationGallery
        :items="publicCertifications(form.certifications)"
      />
      <p
        v-if="!form.certifications.some((item) => item.isPublic)"
        class="blog-editor-note"
      >
        当前没有允许公开的认证。
      </p>
    </div>
    <div v-if="preview" class="public-portal blog-contact-preview">
      <ContactPanel :channels="previewProfile.contactChannels" />
      <p
        v-if="!form.contactChannels.some((channel) => channel.isPublic)"
        class="blog-editor-note"
      >
        当前没有允许公开的联系渠道。
      </p>
    </div>
  </div>
</template>
