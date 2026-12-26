<script setup lang="ts">
  import { ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { setApprovalFormEnabled } from '@/api/integrationApproval'
  import type { ApprovalForm } from '@/types/integrationApproval'

  const props = defineProps<{ row?: ApprovalForm }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ saved: [] }>()

  const startAt = ref(new Date())
  const saving = ref(false)

  watch(open, (value) => {
    if (!value) return
    startAt.value = props.row?.startAt
      ? new Date(props.row.startAt)
      : new Date()
  })

  // Closing while a save is pending would let its reply close the next dialog.
  const beforeClose = (done: () => void) => {
    if (!saving.value) done()
  }

  async function submit() {
    if (!props.row || saving.value) return
    saving.value = true
    try {
      const response = await setApprovalFormEnabled({
        id: props.row.ID,
        enabled: true,
        startAt: startAt.value.toISOString()
      })
      if (response.code === 0) {
        ElMessage.success('审批表单已启用')
        open.value = false
        emit('saved')
      }
    } catch {
      ElMessage.error('启用失败，请重试')
    } finally {
      saving.value = false
    }
  }
</script>

<template>
  <el-dialog
    v-model="open"
    :title="`启用审批表单：${row?.name || row?.approvalCode || ''}`"
    width="520px"
    :close-on-click-modal="false"
    :before-close="beforeClose"
    destroy-on-close
  >
    <el-form label-width="90px" @submit.prevent>
      <el-form-item label="起始时间" required>
        <el-date-picker
          v-model="startAt"
          type="datetime"
          :clearable="false"
          :disabled="saving"
          aria-label="起始时间"
        />
      </el-form-item>
    </el-form>
    <el-alert
      title="这个时间之后通过的审批都会自动生成金蝶单据，包括停用期间通过的。财务已经手工录过的，请把起始时间改到它们之后，否则会重复。"
      type="warning"
      :closable="false"
    />
    <template #footer>
      <el-button :disabled="saving" @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit">
        启用
      </el-button>
    </template>
  </el-dialog>
</template>
