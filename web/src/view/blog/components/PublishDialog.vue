<template>
  <el-dialog
    v-model="visible"
    :title="`发布${resourceLabel}`"
    width="460px"
    @closed="reset"
  >
    <p>确认发布{{ resourceLabel }}《{{ resourceTitle }}》吗？</p>
    <el-form label-width="100px">
      <el-form-item label="发布时间">
        <el-date-picker
          v-model="publishedAt"
          clearable
          placeholder="留空则立即发布"
          type="datetime"
          value-format="YYYY-MM-DDTHH:mm:ssZ"
        />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="submit">
        确认发布
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { PublishPayload } from '@/types/blog'

  type ResourceType = 'article' | 'case'
  type PublishResource = (_data?: PublishPayload) => Promise<boolean>

  const props = defineProps<{
    modelValue: boolean
    resourceType: ResourceType
    resourceTitle: string
    validateBeforePublish?: () => boolean | Promise<boolean>
    publish: PublishResource
  }>()

  const emit = defineEmits<{
    'update:modelValue': [value: boolean]
    published: []
  }>()

  const publishedAt = ref<string>()
  const submitting = ref(false)
  const visible = computed({
    get: () => props.modelValue,
    set: (value: boolean) => emit('update:modelValue', value)
  })
  const resourceLabel = computed(() =>
    props.resourceType === 'article' ? '文章' : '案例'
  )

  const reset = () => {
    publishedAt.value = undefined
  }

  const submit = async () => {
    if (props.validateBeforePublish && !(await props.validateBeforePublish())) {
      ElMessage.error('请先完善必填内容后再发布')
      return
    }

    submitting.value = true
    try {
      const published = await props.publish({ publishedAt: publishedAt.value })
      if (published) {
        ElMessage.success(`${resourceLabel.value}已发布`)
        emit('published')
        visible.value = false
      }
    } finally {
      submitting.value = false
    }
  }
</script>
