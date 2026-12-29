<script setup lang="ts">
  import { reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { createRdProject, updateRdProject } from '@/api/rdProject'
  import type { RdPerson, RdProject, RdProjectInput } from '@/types/rdProject'
  import { beijingToday, stageOptions } from '../rdView'

  const props = defineProps<{ project?: RdProject; people: RdPerson[] }>()
  const emit = defineEmits<{ close: []; saved: [id: number] }>()

  const old = props.project
  const form = reactive<RdProjectInput>({
    id: old?.id,
    code: old?.code ?? '',
    name: old?.name ?? '',
    managerNo: old?.managerNo ?? '',
    scope: old?.scope ?? '',
    budget: old?.budget ?? 0,
    startDate: old?.startDate ?? beijingToday(),
    endDate: old?.endDate ?? '',
    stage: old?.stage ?? 'research',
    approvalNo: '',
    reason: ''
  })
  const busy = ref(false)

  async function save() {
    busy.value = true
    try {
      if (old) {
        const reply = await updateRdProject({ ...form })
        if (reply.code !== 0) return
        emit('saved', old.id)
      } else {
        const reply = await createRdProject({ ...form })
        if (reply.code !== 0) return
        emit('saved', reply.data)
      }
      ElMessage.success('已保存')
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <el-dialog
    model-value
    append-to-body
    :title="old ? '修改项目' : '登记项目'"
    width="min(600px, 94vw)"
    @close="emit('close')"
  >
    <el-form label-width="96px">
      <el-form-item label="项目编号" required>
        <el-input v-model="form.code" :disabled="Boolean(old)" />
      </el-form-item>
      <el-form-item label="项目名称" required>
        <el-input v-model="form.name" />
      </el-form-item>
      <el-form-item label="项目经理" required>
        <el-select v-model="form.managerNo" filterable placeholder="请选择">
          <el-option
            v-for="one in people.filter((person) => person.enabled)"
            :key="one.employeeNo"
            :label="`${one.name}（${one.employeeNo}）`"
            :value="one.employeeNo"
          />
        </el-select>
      </el-form-item>
      <el-form-item label="开始日期" required>
        <el-date-picker
          v-model="form.startDate"
          value-format="YYYY-MM-DD"
          :clearable="false"
          :disabled="Boolean(old)"
        />
      </el-form-item>
      <el-form-item label="计划结束" required>
        <el-date-picker v-model="form.endDate" value-format="YYYY-MM-DD" />
      </el-form-item>
      <el-form-item v-if="!old" label="阶段" required>
        <el-radio-group v-model="form.stage">
          <el-radio
            v-for="one in stageOptions"
            :key="one.value"
            :value="one.value"
          >
            {{ one.label }}
          </el-radio>
        </el-radio-group>
      </el-form-item>
      <el-form-item label="预算（元）">
        <el-input-number
          v-model="form.budget"
          :min="0"
          :precision="0"
          :controls="false"
        />
      </el-form-item>
      <el-form-item label="项目范围">
        <el-input v-model="form.scope" type="textarea" :rows="3" />
      </el-form-item>
      <el-form-item label="审批编号">
        <el-input
          v-model="form.approvalNo"
          :placeholder="old ? '这次变更的飞书审批编号' : '飞书立项审批编号'"
        />
      </el-form-item>
      <el-form-item v-if="old" label="变更原因" required>
        <el-input v-model="form.reason" maxlength="500" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('close')">取消</el-button>
      <el-button type="primary" :loading="busy" @click="save">保存</el-button>
    </template>
  </el-dialog>
</template>
