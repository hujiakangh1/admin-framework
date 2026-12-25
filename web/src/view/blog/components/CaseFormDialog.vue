<script setup lang="ts">
  import { nextTick, reactive, ref, watch } from 'vue'
  import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
  import { createCase, updateCase } from '@/api/blog/admin'
  import type { AdminCaseStudy } from '@/types/blog'
  import { useUserStore } from '@/pinia'
  import { casePayload } from './editor'
  import { draftKey } from './localDraft'
  import { useDraftGuard } from './useDraftGuard'
  import BlogImagePicker from './BlogImagePicker.vue'
  import MarkdownEditor from './MarkdownEditor.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{ item?: AdminCaseStudy }>()
  const emit = defineEmits<{ saved: [] }>()
  const form = reactive(casePayload())
  const formRef = ref<FormInstance>()
  const saving = ref(false)
  const error = ref('')
  const preview = ref(false)
  const userStore = useUserStore()
  const draft = useDraftGuard(form, casePayload)
  const draftNote = draft.note
  const rules: FormRules = {
    slug: [
      { required: true, message: '请输入 Slug', trigger: 'blur' },
      {
        pattern: /^[a-z0-9]+(?:-[a-z0-9]+)*$/,
        min: 2,
        max: 120,
        message: '使用 2–120 位小写字母、数字及中划线',
        trigger: 'blur'
      }
    ]
  }
  const sections = [
    { key: 'painPoints', label: '背景与痛点' },
    { key: 'solution', label: '解决方案' },
    { key: 'technicalImplementation', label: '技术实现' },
    { key: 'resultMetrics', label: '成果指标' }
  ] as const
  watch(open, (value) => {
    if (value) {
      Object.assign(form, casePayload(props.item))
      error.value = ''
      preview.value = false
      formRef.value?.clearValidate()
      const item = props.item
      void draft.start({
        key: draftKey(userStore.userInfo.uuid, 'case', item?.id),
        updatedAt: item?.updatedAt || '',
        keep: item?.publishedAt ? { slug: item.slug } : undefined
      })
    }
  })
  async function close() {
    if (await draft.confirmClose()) open.value = false
  }
  async function save() {
    if (saving.value || !(await formRef.value?.validate().catch(() => false)))
      return
    saving.value = true
    error.value = ''
    try {
      const payload = casePayload(form)
      const response = props.item
        ? await updateCase(props.item.id, payload)
        : await createCase(payload)
      if (response.code === 0) {
        ElMessage.success('案例已保存')
        draft.finish()
        open.value = false
        emit('saved')
      } else error.value = response.msg || '保存失败，请重试'
    } catch {
      error.value = '保存失败，请检查网络后重试'
    } finally {
      saving.value = false
    }
  }
  async function saveFromPreview() {
    preview.value = false
    await nextTick()
    await save()
  }
</script>
<template>
  <el-dialog
    v-model="open"
    :title="item ? '编辑项目案例' : '新建案例草稿'"
    width="min(1000px, 95vw)"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    :before-close="close"
    class="blog-editor"
    ><el-alert
      v-if="item?.status === 'published'"
      title="案例已发布，保存会更新公开内容。如需私下编辑，请先下线。"
      type="warning"
      :closable="false"
    /><el-alert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
    /><el-switch
      v-model="preview"
      active-text="结构化预览"
      inactive-text="编辑内容"
    />
    <div v-if="preview" class="blog-case-preview">
      <h1>{{ form.title }}</h1>
      <p>{{ form.scenario }} · {{ form.resultSummary }}</p>
      <p v-if="form.myRole.trim()">我的角色：{{ form.myRole }}</p>
      <section v-for="section in sections" :key="section.key">
        <h2>{{ section.label }}</h2>
        <MarkdownArticle
          v-if="form[section.key]"
          :markdown="form[section.key]"
          breaks
          flag-blocked-images
        />
        <p v-else class="preserve-lines">暂未填写</p>
      </section>
    </div>
    <el-form
      v-else
      ref="formRef"
      :model="form"
      :rules="rules"
      label-position="top"
      :disabled="saving"
      ><div class="blog-form-grid">
        <el-form-item label="案例标题"
          ><el-input v-model="form.title" maxlength="200" /></el-form-item
        ><el-form-item label="Slug（公开链接标识）" prop="slug"
          ><el-input
            v-model="form.slug"
            :disabled="Boolean(item?.publishedAt)"
            placeholder="例如 erp-order-integration" /></el-form-item
        ><el-form-item label="行业 / 场景"
          ><el-input v-model="form.scenario" maxlength="300" /></el-form-item
        ><el-form-item label="一句话成果"
          ><el-input v-model="form.resultSummary" maxlength="1000"
        /></el-form-item>
        <el-form-item label="我的角色（选填）"
          ><el-input
            v-model="form.myRole"
            maxlength="300"
            placeholder="例如 方案设计、BOS 插件开发、接口联调"
        /></el-form-item>
      </div>
      <el-form-item
        v-for="section in sections"
        :key="section.key"
        :label="section.label"
        ><MarkdownEditor
          v-model="form[section.key]"
          :rows="6"
          :maxlength="100000"
          placeholder="支持 Markdown，可用工具栏插入图片、表格等。" /></el-form-item
      ><el-form-item label="技术栈（最多 20 项）"
        ><div class="blog-repeat-list">
          <div
            v-for="(_, index) in form.technologyStack"
            :key="index"
            class="blog-repeat-row"
          >
            <el-input
              v-model="form.technologyStack[index]"
              maxlength="300"
            /><el-button
              type="danger"
              link
              @click="form.technologyStack.splice(index, 1)"
              >移除</el-button
            >
          </div>
          <el-button
            :disabled="form.technologyStack.length >= 20"
            @click="form.technologyStack.push('')"
            >添加技术</el-button
          >
        </div></el-form-item
      >
      <div class="blog-form-grid">
        <el-form-item label="封面图"
          ><BlogImagePicker v-model="form.coverImageUrl"
        /></el-form-item>
        <div>
          <el-form-item label="排序（数字越小越靠前）"
            ><el-input-number
              v-model="form.sortOrder"
              :min="-100000"
              :max="100000" /></el-form-item
          ><el-checkbox v-model="form.featured">首页精选案例</el-checkbox>
        </div>
      </div></el-form
    ><template #footer
      ><span class="blog-editor-note" role="status">{{
        draftNote || '保存后可从列表单独发布。'
      }}</span
      ><el-button :disabled="saving" @click="close">取消</el-button
      ><el-button
        type="primary"
        :loading="saving"
        @click="saveFromPreview"
        >{{
          item?.status === 'published' ? '保存公开内容' : '保存草稿'
        }}</el-button
      ></template
    ></el-dialog
  >
</template>
