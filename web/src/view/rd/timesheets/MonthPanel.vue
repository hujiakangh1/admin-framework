<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    addRdAdjustment,
    exportRdMonth,
    getRdAdjustments,
    getRdBenefits,
    getRdMonth,
    getRdPeople,
    getRdProjects,
    lockRdMonth
  } from '@/api/rdProject'
  import type { RdAdjustment, RdMonth, RdPerson } from '@/types/rdProject'
  import { formatDateTime } from '../../integration/labels'
  import { beijingToday, lastMonth } from '../rdView'

  const month = ref(lastMonth())
  const view = ref<RdMonth>()
  const adjustments = ref<RdAdjustment[]>([])
  const people = ref<RdPerson[]>([])
  const targets = ref<{ value: string; label: string }[]>([])
  const failed = ref(false)
  const busy = ref(false)
  const adding = ref(false)
  const form = reactive({
    employeeNo: '',
    workDate: '',
    target: '',
    hours: 0,
    reason: ''
  })

  const ended = computed(() => month.value < beijingToday().slice(0, 7))
  const canLock = computed(
    () => view.value && !view.value.lockedAt && ended.value
  )

  async function load() {
    const asked = month.value
    try {
      const [summary, list] = await Promise.all([
        getRdMonth(asked),
        getRdAdjustments(asked)
      ])
      if (summary.code !== 0 || list.code !== 0) throw new Error()
      if (asked !== month.value) return
      view.value = summary.data
      adjustments.value = list.data
      failed.value = false
    } catch {
      failed.value = true
    }
  }

  async function lock() {
    const now = view.value
    if (!now) return
    try {
      await ElMessageBox.confirm(
        `锁定后不能解锁，差错只能登记调整。${now.missing.length} 人没有提交工时，另有 ${now.draft} 小时没有提交，锁定后都不计入。`,
        `锁定 ${now.month}`,
        { confirmButtonText: '锁定', cancelButtonText: '取消', type: 'warning' }
      )
    } catch {
      return
    }
    busy.value = true
    try {
      const reply = await lockRdMonth(now.month)
      if (reply.code === 0) ElMessage.success('已锁定')
      await load()
    } catch {
      ElMessage.error('锁定失败，请重试')
    } finally {
      busy.value = false
    }
  }

  async function download() {
    busy.value = true
    try {
      const { blob, name } = await exportRdMonth(month.value)
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download = name
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    } catch (error) {
      ElMessage.error((error as Error).message || '导出失败，请重试')
    } finally {
      busy.value = false
    }
  }

  async function startAdding() {
    busy.value = true
    try {
      const [list, projects, benefits] = await Promise.all([
        getRdPeople(),
        getRdProjects(),
        getRdBenefits()
      ])
      if ([list, projects, benefits].some((reply) => reply.code !== 0)) return
      people.value = list.data
      targets.value = [
        ...projects.data.map((one) => ({
          value: `p:${one.id}`,
          label: `${one.code} ${one.name}`
        })),
        { value: 'common', label: '研发公共' },
        ...benefits.data.map((name) => ({
          value: `n:${name}`,
          label: `非研发：${name}`
        }))
      ]
      Object.assign(form, {
        employeeNo: '',
        workDate: '',
        target: '',
        hours: 0,
        reason: ''
      })
      adding.value = true
    } catch {
      ElMessage.error('加载失败，请重试')
    } finally {
      busy.value = false
    }
  }

  async function add() {
    busy.value = true
    try {
      const reply = await addRdAdjustment({
        month: month.value,
        ...form,
        workDate: form.workDate ?? ''
      })
      if (reply.code !== 0) return
      ElMessage.success('已登记')
      adding.value = false
      await load()
    } catch {
      ElMessage.error('登记失败，请重试')
    } finally {
      busy.value = false
    }
  }

  onMounted(load)
</script>

<template>
  <div class="integration-toolbar">
    <div class="integration-toolbar__actions">
      <el-date-picker
        v-model="month"
        type="month"
        value-format="YYYY-MM"
        :clearable="false"
        aria-label="月份"
        style="width: 140px"
        @change="load"
      />
      <el-button :disabled="busy" @click="download">导出 Excel</el-button>
    </div>
    <el-button
      v-if="canLock"
      type="primary"
      :disabled="busy || Boolean(view?.submitted)"
      @click="lock"
    >
      锁定这个月
    </el-button>
  </div>
  <el-alert
    v-if="failed"
    title="加载失败，请重新选择月份。"
    type="error"
    :closable="false"
    class="integration-alert"
  />
  <el-descriptions v-if="view" :column="1" border>
    <el-descriptions-item label="状态">
      <template v-if="view.lockedAt">
        已锁定（{{ formatDateTime(view.lockedAt) }}）
      </template>
      <template v-else-if="!ended">还没有结束，不能锁定</template>
      <template v-else-if="view.submitted">
        未锁定，要先处理完待确认的工时
      </template>
      <template v-else>未锁定</template>
    </el-descriptions-item>
    <el-descriptions-item label="已确认">
      {{ view.confirmed }} 小时
    </el-descriptions-item>
    <el-descriptions-item label="待确认">
      {{ view.submitted }} 小时
    </el-descriptions-item>
    <el-descriptions-item label="没有提交">
      {{ view.draft }} 小时
    </el-descriptions-item>
    <el-descriptions-item label="整月没有提交的人">
      {{ view.missing.join('、') || '无' }}
    </el-descriptions-item>
  </el-descriptions>

  <div class="integration-toolbar" style="margin-top: 24px">
    <span>
      <strong>记入 {{ month }} 的调整</strong>
      <span class="integration-hint">用来更正已锁定月份的工时</span>
    </span>
    <el-button
      :disabled="busy || !view || Boolean(view.lockedAt)"
      @click="startAdding"
    >
      登记调整
    </el-button>
  </div>
  <el-table :data="adjustments" row-key="id" empty-text="没有调整">
    <el-table-column label="姓名" min-width="130">
      <template #default="{ row }">
        {{ row.name }}（{{ row.employeeNo }}）
      </template>
    </el-table-column>
    <el-table-column label="原日期" prop="workDate" width="110" />
    <el-table-column label="去向" prop="label" min-width="180" />
    <el-table-column label="增减" width="80">
      <template #default="{ row }">
        {{ row.hours > 0 ? '+' : '' }}{{ row.hours }}
      </template>
    </el-table-column>
    <el-table-column label="原因" prop="reason" min-width="180" />
  </el-table>

  <el-dialog
    v-model="adding"
    :title="`登记调整（记入 ${month}）`"
    width="min(480px, 94vw)"
  >
    <el-form label-width="84px">
      <el-form-item label="人员" required>
        <el-select v-model="form.employeeNo" filterable placeholder="请选择">
          <el-option
            v-for="one in people"
            :key="one.employeeNo"
            :label="`${one.name}（${one.employeeNo}）`"
            :value="one.employeeNo"
          />
        </el-select>
      </el-form-item>
      <el-form-item label="原日期" required>
        <el-date-picker v-model="form.workDate" value-format="YYYY-MM-DD" />
      </el-form-item>
      <el-form-item label="去向" required>
        <el-select v-model="form.target" filterable placeholder="请选择">
          <el-option
            v-for="one in targets"
            :key="one.value"
            :label="one.label"
            :value="one.value"
          />
        </el-select>
      </el-form-item>
      <el-form-item label="增减工时" required>
        <el-input-number
          v-model="form.hours"
          :min="-24"
          :max="24"
          :step="0.5"
          step-strictly
        />
        <span class="integration-hint">减少填负数</span>
      </el-form-item>
      <el-form-item label="原因" required>
        <el-input v-model="form.reason" maxlength="200" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="adding = false">取消</el-button>
      <el-button type="primary" :loading="busy" @click="add">登记</el-button>
    </template>
  </el-dialog>
</template>
