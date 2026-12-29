<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { getRdProgress } from '@/api/rdProject'
  import type { RdPersonWeek } from '@/types/rdProject'
  import { addDays, beijingToday, mondayOf } from '../rdView'

  const monday = ref(mondayOf(beijingToday()))
  const rows = ref<RdPersonWeek[]>([])
  const onlyMissing = ref(false)
  const loading = ref(false)
  const failed = ref(false)

  const isMissing = (row: RdPersonWeek) => row.submitted + row.confirmed === 0
  const missing = computed(() => rows.value.filter(isMissing))

  async function load() {
    const asked = monday.value
    loading.value = true
    try {
      const reply = await getRdProgress(asked)
      if (reply.code !== 0) throw new Error()
      if (asked !== monday.value) return
      rows.value = reply.data
      failed.value = false
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  function show(date: string) {
    monday.value = mondayOf(date)
    void load()
  }

  onMounted(load)
</script>

<template>
  <div class="integration-toolbar">
    <div class="integration-toolbar__actions">
      <el-button @click="show(addDays(monday, -7))">上一周</el-button>
      <el-date-picker
        :model-value="monday"
        value-format="YYYY-MM-DD"
        :clearable="false"
        aria-label="选择一周"
        style="width: 150px"
        @update:model-value="show"
      />
      <el-button @click="show(addDays(monday, 7))">下一周</el-button>
    </div>
    <el-checkbox v-model="onlyMissing">
      只看还没提交的（{{ missing.length }} 人）
    </el-checkbox>
  </div>
  <el-alert
    v-if="failed"
    title="加载失败，请重试。"
    type="error"
    :closable="false"
    class="integration-alert"
  />
  <el-table
    v-loading="loading"
    :data="onlyMissing ? missing : rows"
    row-key="employeeNo"
    empty-text="没有人员"
  >
    <el-table-column label="姓名" min-width="140">
      <template #default="{ row }">
        {{ row.name }}（{{ row.employeeNo }}）
      </template>
    </el-table-column>
    <el-table-column label="部门" prop="department" min-width="120" />
    <el-table-column label="未提交（小时）" prop="draft" width="130" />
    <el-table-column label="待确认" prop="submitted" width="90" />
    <el-table-column label="已确认" prop="confirmed" width="90" />
    <el-table-column label="情况" width="100">
      <template #default="{ row }">
        <el-tag :type="isMissing(row) ? 'danger' : 'success'" size="small">
          {{ isMissing(row) ? '没有提交' : '已提交' }}
        </el-tag>
      </template>
    </el-table-column>
  </el-table>
</template>
