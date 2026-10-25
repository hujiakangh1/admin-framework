<template>
  <el-dialog
    v-model="visible"
    :title="caseStudy ? '编辑案例' : '新建案例'"
    width="900px"
    destroy-on-close
    @closed="reset"
  >
    <el-form ref="formRef" :model="form" :rules="rules" label-width="110px">
      <el-form-item label="标题" prop="title">
        <el-input v-model="form.title" />
      </el-form-item>
      <el-form-item label="Slug" prop="slug">
        <el-input v-model="form.slug" />
      </el-form-item>
      <el-form-item label="业务场景" prop="scenario">
        <el-input v-model="form.scenario" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="成果摘要" prop="resultSummary">
        <el-input v-model="form.resultSummary" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="业务痛点">
        <el-input v-model="form.painPoints" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="解决方案">
        <el-input v-model="form.solution" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="技术实现">
        <el-input
          v-model="form.technicalImplementation"
          :rows="3"
          type="textarea"
        />
      </el-form-item>
      <el-form-item label="成果指标">
        <el-input v-model="form.resultMetrics" :rows="3" type="textarea" />
      </el-form-item>
      <el-form-item label="技术栈">
        <div class="technology-stack">
          <div
            v-for="(_, index) in form.technologyStack"
            :key="index"
            class="technology-row"
          >
            <el-input v-model="form.technologyStack[index]" />
            <el-button link type="danger" @click="removeTechnology(index)">
              删除
            </el-button>
          </div>
          <el-button @click="addTechnology">添加技术项</el-button>
        </div>
      </el-form-item>
      <el-form-item label="封面图">
        <SelectImage v-model="form.coverImageUrl" file-type="image" />
      </el-form-item>
      <el-form-item label="排序">
        <el-input-number v-model="form.sortOrder" :min="0" />
      </el-form-item>
      <el-form-item label="精选">
        <el-switch v-model="form.featured" />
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
  import { createAdminCase, updateAdminCase } from '@/api/blog/admin'
  import type { AdminCaseStudy, SaveCaseStudyPayload } from '@/types/blog'

  const isSafeMediaUrl = (url: string): boolean => !url.trim().startsWith('data:')

  const props = defineProps<{
    modelValue: boolean
    caseStudy?: AdminCaseStudy
  }>()

  const emit = defineEmits<{
    'update:modelValue': [value: boolean]
    saved: []
  }>()

  const emptyForm = (): SaveCaseStudyPayload => ({
    title: '',
    slug: '',
    scenario: '',
    resultSummary: '',
    painPoints: '',
    solution: '',
    technicalImplementation: '',
    resultMetrics: '',
    technologyStack: [],
    coverImageUrl: '',
    sortOrder: 0,
    featured: false
  })

  const formRef = ref<FormInstance>()
  const submitting = ref(false)
  const form = reactive<SaveCaseStudyPayload>(emptyForm())
  const visible = computed({
    get: () => props.modelValue,
    set: (value: boolean) => emit('update:modelValue', value)
  })
  const rules: FormRules<SaveCaseStudyPayload> = {
    title: [{ required: true, message: '请输入标题', trigger: 'blur' }],
    slug: [{ required: true, message: '请输入 Slug', trigger: 'blur' }],
    scenario: [{ required: true, message: '请输入业务场景', trigger: 'blur' }],
    resultSummary: [
      { required: true, message: '请输入成果摘要', trigger: 'blur' }
    ]
  }

  const reset = () => {
    Object.assign(form, emptyForm())
    formRef.value?.clearValidate()
  }

  const assignCase = (caseStudy?: AdminCaseStudy) => {
    Object.assign(form, emptyForm(), caseStudy, {
      technologyStack: [...(caseStudy?.technologyStack ?? [])]
    })
  }

  watch(
    () => [props.modelValue, props.caseStudy] as const,
    ([isVisible, caseStudy]) => {
      if (isVisible) {
        assignCase(caseStudy)
      }
    },
    { immediate: true }
  )

  const addTechnology = () => form.technologyStack.push('')
  const removeTechnology = (index: number) => form.technologyStack.splice(index, 1)

  const save = async () => {
    const valid = await formRef.value?.validate().catch(() => false)
    if (!valid) return
    if (!isSafeMediaUrl(form.coverImageUrl)) {
      ElMessage.error('封面图不能使用 data: URL')
      return
    }

    submitting.value = true
    try {
      const payload: SaveCaseStudyPayload = {
        ...form,
        technologyStack: form.technologyStack.map((item) => item.trim()).filter(Boolean)
      }
      const response = props.caseStudy
        ? await updateAdminCase(props.caseStudy.id, payload)
        : await createAdminCase(payload)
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

<style scoped>
  .technology-stack {
    width: 100%;
  }

  .technology-row {
    display: flex;
    gap: 8px;
    margin-bottom: 8px;
  }
</style>
