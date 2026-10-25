<template>
  <el-dialog
    v-model="visible"
    :title="article ? '编辑文章' : '新建文章'"
    width="900px"
    destroy-on-close
    @closed="reset"
  >
    <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
      <el-form-item label="标题" prop="title">
        <el-input v-model="form.title" />
      </el-form-item>
      <el-form-item label="Slug" prop="slug">
        <el-input v-model="form.slug" />
      </el-form-item>
      <el-form-item label="摘要" prop="summary">
        <el-input v-model="form.summary" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="封面图" prop="coverImageUrl">
        <SelectImage v-model="form.coverImageUrl" file-type="image" />
      </el-form-item>
      <el-form-item label="精选">
        <el-switch v-model="form.featured" />
      </el-form-item>
      <el-form-item label="SEO 描述">
        <el-input v-model="form.seoDescription" :rows="2" type="textarea" />
      </el-form-item>
      <el-form-item label="Markdown" prop="contentMarkdown">
        <el-input
          v-model="form.contentMarkdown"
          :rows="12"
          type="textarea"
        />
      </el-form-item>
      <el-form-item label="安全预览">
        <MarkdownArticle :markdown="form.contentMarkdown" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="save">
        保存草稿
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue'
  import type { FormInstance, FormRules } from 'element-plus'
  import { ElMessage } from 'element-plus'
  import SelectImage from '@/components/selectImage/selectImage.vue'
  import MarkdownArticle from '@/components/public/MarkdownArticle.vue'
  import {
    createAdminArticle,
    updateAdminArticle
  } from '@/api/blog/admin'
  import type { AdminArticle, SaveArticlePayload } from '@/types/blog'

  const isSafeMediaUrl = (url: string): boolean => !url.trim().startsWith('data:')

  const props = defineProps<{
    modelValue: boolean
    article?: AdminArticle
  }>()

  const emit = defineEmits<{
    'update:modelValue': [value: boolean]
    saved: []
  }>()

  const emptyForm = (): SaveArticlePayload => ({
    title: '',
    slug: '',
    summary: '',
    contentMarkdown: '',
    coverImageUrl: '',
    seoDescription: '',
    featured: false
  })

  const formRef = ref<FormInstance>()
  const submitting = ref(false)
  const form = reactive<SaveArticlePayload>(emptyForm())
  const visible = computed({
    get: () => props.modelValue,
    set: (value: boolean) => emit('update:modelValue', value)
  })
  const rules: FormRules<SaveArticlePayload> = {
    title: [{ required: true, message: '请输入标题', trigger: 'blur' }],
    slug: [{ required: true, message: '请输入 Slug', trigger: 'blur' }],
    summary: [{ required: true, message: '请输入摘要', trigger: 'blur' }],
    contentMarkdown: [
      { required: true, message: '请输入 Markdown 内容', trigger: 'blur' }
    ]
  }

  const reset = () => {
    Object.assign(form, emptyForm())
    formRef.value?.clearValidate()
  }

  const assignArticle = (article?: AdminArticle) => {
    Object.assign(form, emptyForm(), article)
  }

  watch(
    () => [props.modelValue, props.article] as const,
    ([isVisible, article]) => {
      if (isVisible) {
        assignArticle(article)
      }
    },
    { immediate: true }
  )

  const save = async () => {
    const valid = await formRef.value?.validate().catch(() => false)
    if (!valid) return
    if (!isSafeMediaUrl(form.coverImageUrl)) {
      ElMessage.error('封面图不能使用 data: URL')
      return
    }

    submitting.value = true
    try {
      const response = props.article
        ? await updateAdminArticle(props.article.id, { ...form })
        : await createAdminArticle({ ...form })
      if (response.code === 0) {
        ElMessage.success('草稿已保存')
        emit('saved')
        visible.value = false
      }
    } finally {
      submitting.value = false
    }
  }
</script>
