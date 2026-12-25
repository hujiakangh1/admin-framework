<script setup lang="ts">
  import { reactive, ref, watch } from 'vue'
  import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
  import { createArticle, updateArticle } from '@/api/blog/admin'
  import type { AdminArticle } from '@/types/blog'
  import { useUserStore } from '@/pinia'
  import { articlePayload } from './editor'
  import { draftKey } from './localDraft'
  import { useDraftGuard } from './useDraftGuard'
  import BlogImagePicker from './BlogImagePicker.vue'
  import MarkdownEditor from './MarkdownEditor.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{ article?: AdminArticle }>()
  const emit = defineEmits<{ saved: [] }>()
  const form = reactive(articlePayload())
  const formRef = ref<FormInstance>()
  const saving = ref(false)
  const error = ref('')
  const tab = ref('edit')
  const userStore = useUserStore()
  const draft = useDraftGuard(form, articlePayload)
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
  watch(open, (value) => {
    if (value) {
      Object.assign(form, articlePayload(props.article))
      error.value = ''
      tab.value = 'edit'
      formRef.value?.clearValidate()
      const article = props.article
      void draft.start({
        key: draftKey(userStore.userInfo.uuid, 'article', article?.id),
        updatedAt: article?.updatedAt || '',
        keep: article?.publishedAt ? { slug: article.slug } : undefined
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
      const payload = articlePayload(form)
      const response = props.article
        ? await updateArticle(props.article.id, payload)
        : await createArticle(payload)
      if (response.code === 0) {
        ElMessage.success('文章已保存')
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
</script>
<template>
  <el-dialog
    v-model="open"
    :title="article ? '编辑文章' : '新建文章草稿'"
    width="min(1000px, 95vw)"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    :before-close="close"
    class="blog-editor"
    ><el-alert
      v-if="article?.status === 'published'"
      title="这篇文章已发布，保存会更新公开内容。如需私下编辑，请先下线。"
      type="warning"
      :closable="false"
    /><el-alert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
    /><el-form
      ref="formRef"
      :model="form"
      :rules="rules"
      label-position="top"
      :disabled="saving"
      ><div class="blog-form-grid">
        <el-form-item label="文章标题"
          ><el-input
            v-model="form.title"
            maxlength="200"
            show-word-limit /></el-form-item
        ><el-form-item label="Slug（公开链接标识）" prop="slug"
          ><el-input
            v-model="form.slug"
            :disabled="Boolean(article?.publishedAt)"
            placeholder="例如 bos-plugin-guide"
        /></el-form-item>
      </div>
      <el-form-item label="摘要"
        ><el-input
          v-model="form.summary"
          type="textarea"
          :rows="3"
          maxlength="1000"
          show-word-limit /></el-form-item
      ><el-tabs v-model="tab"
        ><el-tab-pane label="Markdown 正文" name="edit"
          ><MarkdownEditor
            v-model="form.contentMarkdown"
            :rows="16"
            :maxlength="500000"
            placeholder="使用 Markdown 编写正文，可用工具栏插入图片、表格等。标题、摘要和正文在发布前必填。" /></el-tab-pane
        ><el-tab-pane label="安全预览" name="preview"
          ><MarkdownArticle
            :markdown="form.contentMarkdown"
            flag-blocked-images /></el-tab-pane
      ></el-tabs>
      <div class="blog-form-grid">
        <el-form-item label="封面图"
          ><BlogImagePicker v-model="form.coverImageUrl"
        /></el-form-item>
        <div>
          <el-form-item label="SEO 描述（可选，默认使用摘要）"
            ><el-input
              v-model="form.seoDescription"
              type="textarea"
              :rows="3"
              maxlength="300" /></el-form-item
          ><el-form-item
            ><el-checkbox v-model="form.featured"
              >精选文章</el-checkbox
            ></el-form-item
          >
        </div>
      </div></el-form
    ><template #footer
      ><span class="blog-editor-note" role="status">{{
        draftNote || '保存后可从列表单独发布。'
      }}</span
      ><el-button :disabled="saving" @click="close">取消</el-button
      ><el-button type="primary" :loading="saving" @click="save">{{
        article?.status === 'published' ? '保存公开内容' : '保存草稿'
      }}</el-button></template
    ></el-dialog
  >
</template>
