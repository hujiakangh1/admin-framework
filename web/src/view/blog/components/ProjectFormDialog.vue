<script setup lang="ts">
  import { reactive, ref, watch } from 'vue'
  import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
  import { createProject, updateProject } from '@/api/blog/admin'
  import type {
    AdminGitHubProject,
    SaveGitHubProjectPayload
  } from '@/types/blog'
  import { isLikelyRepositoryUrl } from '@/utils/githubProjects'
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{ item?: AdminGitHubProject }>()
  const emit = defineEmits<{ saved: [] }>()
  const blank = (): SaveGitHubProjectPayload => ({
    repositoryUrl: '',
    customDescription: '',
    sortOrder: 0,
    isPublic: false,
    featured: false
  })
  const form = reactive(blank())
  const formRef = ref<FormInstance>()
  const saving = ref(false)
  const error = ref('')
  const rules: FormRules = {
    repositoryUrl: [
      { required: true, message: '请输入仓库地址', trigger: 'blur' },
      {
        validator: (_rule, value: string, callback) =>
          isLikelyRepositoryUrl(value)
            ? callback()
            : callback(new Error('请填写 github.com 或 gitee.com 的仓库地址')),
        trigger: 'blur'
      }
    ]
  }
  watch(open, (value) => {
    if (!value) return
    const item = props.item
    Object.assign(
      form,
      item
        ? {
            repositoryUrl: item.repositoryUrl,
            customDescription: item.customDescription,
            sortOrder: item.sortOrder,
            isPublic: item.isPublic,
            featured: item.featured
          }
        : blank()
    )
    error.value = ''
    formRef.value?.clearValidate()
  })
  watch(
    () => form.isPublic,
    (isPublic) => {
      if (!isPublic) form.featured = false
    }
  )
  async function save() {
    if (saving.value || !(await formRef.value?.validate().catch(() => false)))
      return
    saving.value = true
    error.value = ''
    try {
      const payload: SaveGitHubProjectPayload = {
        ...form,
        repositoryUrl: form.repositoryUrl.trim(),
        customDescription: form.customDescription.trim(),
        featured: form.isPublic && form.featured
      }
      const response = props.item
        ? await updateProject(props.item.id, payload)
        : await createProject(payload)
      if (response.code === 0) {
        ElMessage.success('开源项目已保存')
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
    :title="item ? '编辑开源项目' : '新增开源项目'"
    width="min(640px, 95vw)"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
  >
    <el-alert
      title="保存后立即影响公开网站；修改仓库地址会重新同步。"
      type="info"
      :closable="false"
      show-icon
    />
    <el-alert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
      class="project-form-error"
    />
    <el-form
      ref="formRef"
      :model="form"
      :rules="rules"
      label-position="top"
      class="project-form"
      @submit.prevent="save"
    >
      <el-form-item label="仓库地址" prop="repositoryUrl">
        <el-input
          v-model="form.repositoryUrl"
          placeholder="https://github.com/用户名/仓库名 或 https://gitee.com/用户名/仓库名"
          maxlength="300"
        />
      </el-form-item>
      <el-form-item label="自定义简介（可选）" prop="customDescription">
        <el-input
          v-model="form.customDescription"
          maxlength="300"
          show-word-limit
          :placeholder="item?.githubDescription || '留空则使用仓库平台上的简介'"
          @keydown.enter.prevent
        />
      </el-form-item>
      <el-form-item label="排序（数字越小越靠前）" prop="sortOrder">
        <el-input-number
          v-model="form.sortOrder"
          :min="-100000"
          :max="100000"
          :step="1"
          step-strictly
        />
      </el-form-item>
      <el-form-item>
        <el-checkbox v-model="form.isPublic">允许在公开网站展示</el-checkbox>
        <el-checkbox v-model="form.featured" :disabled="!form.isPublic"
          >首页精选</el-checkbox
        >
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-dialog>
</template>
<style scoped>
  .project-form {
    margin-top: 16px;
  }
  .project-form-error {
    margin-top: 12px;
  }
</style>
