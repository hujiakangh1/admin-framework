<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { publishArticle, publishCase } from '@/api/blog/admin'
  import type { AdminArticle, AdminCaseStudy } from '@/types/blog'
  import {
    articlePayload,
    casePayload,
    missingArticleFields,
    missingCaseFields
  } from './editor'
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{
    kind: 'article' | 'case'
    item?: AdminArticle | AdminCaseStudy
  }>()
  const emit = defineEmits<{ published: [] }>()
  const saving = ref(false)
  const date = ref<Date | null>(null)
  const error = ref('')
  const missing = computed(() =>
    !props.item
      ? ['内容']
      : props.kind === 'article'
        ? missingArticleFields(articlePayload(props.item as AdminArticle))
        : missingCaseFields(casePayload(props.item as AdminCaseStudy))
  )
  watch(open, (value) => {
    if (value) {
      date.value = null
      error.value = ''
    }
  })
  async function publish() {
    if (saving.value || !props.item || missing.value.length) return
    saving.value = true
    try {
      const payload = date.value
        ? { publishedAt: date.value.toISOString() }
        : {}
      const response =
        props.kind === 'article'
          ? await publishArticle(props.item.id, payload)
          : await publishCase(props.item.id, payload)
      if (response.code === 0) {
        ElMessage.success('已发布')
        open.value = false
        emit('published')
      } else error.value = response.msg || '发布失败'
    } catch {
      error.value = '发布失败，请检查网络后重试'
    } finally {
      saving.value = false
    }
  }
</script>
<template>
  <el-dialog
    v-model="open"
    title="确认发布"
    width="min(500px, 95vw)"
    :close-on-click-modal="false"
    :show-close="!saving"
    :close-on-press-escape="!saving"
    ><p>
      发布{{ kind === 'article' ? '文章' : '案例' }}「{{
        item?.title || '未命名内容'
      }}」后，所有访客都可以阅读。
    </p>
    <el-alert
      v-if="missing.length"
      :title="`请先编辑并补全：${missing.join('、')}`"
      type="warning"
      :closable="false"
    /><el-alert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
    /><el-form label-position="top"
      ><el-form-item label="发布时间（可选，默认使用当前时间）"
        ><el-date-picker
          v-model="date"
          type="datetime"
          placeholder="默认当前时间"
          :disabled="saving" /></el-form-item
    ></el-form>
    <p class="blog-editor-note">
      时间用于显示和排序，确认后立即公开。发布后 Slug 将锁定。
    </p>
    <template #footer
      ><el-button :disabled="saving" @click="open = false">取消</el-button
      ><el-button
        type="primary"
        :disabled="missing.length > 0"
        :loading="saving"
        @click="publish"
        >确认发布</el-button
      ></template
    ></el-dialog
  >
</template>
