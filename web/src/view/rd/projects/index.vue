<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue'
  import { getRdPeople, getRdProjects } from '@/api/rdProject'
  import type { RdPerson, RdProject } from '@/types/rdProject'
  import { labelOf, statusOptions, statusType } from '../rdView'
  import ProjectDrawer from './ProjectDrawer.vue'
  import ProjectForm from './ProjectForm.vue'
  import '../../integration/integration.scss'

  defineOptions({ name: 'RdProjects' })

  const projects = ref<RdProject[]>([])
  const people = ref<RdPerson[]>([])
  const keyword = ref('')
  const status = ref('')
  const loading = ref(false)
  const failed = ref(false)
  const creating = ref(false)
  const openId = ref(0)

  const shown = computed(() => {
    const word = keyword.value.trim()
    return projects.value.filter(
      (one) =>
        (!status.value || one.status === status.value) &&
        [one.code, one.name, one.managerName].some((text) =>
          text.includes(word)
        )
    )
  })

  async function load() {
    loading.value = true
    try {
      const [list, all] = await Promise.all([getRdProjects(), getRdPeople()])
      if (list.code !== 0 || all.code !== 0) throw new Error()
      projects.value = list.data
      people.value = all.data
      failed.value = false
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }

  async function created(id: number) {
    creating.value = false
    await load()
    openId.value = id
  }

  onMounted(load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>项目台账</h1>
      <p>
        登记研发项目和每次变更。只有“进行中”的项目能填工时，并且只有成员能填。
      </p>
    </div>
    <el-alert
      v-if="failed"
      title="加载失败，请刷新页面重试。"
      type="error"
      :closable="false"
      class="integration-alert"
    />
    <div class="gva-table-box">
      <div class="integration-toolbar">
        <div class="integration-toolbar__actions">
          <el-input
            v-model="keyword"
            clearable
            placeholder="编号、名称或项目经理"
            style="width: 220px"
          />
          <el-select
            v-model="status"
            clearable
            placeholder="全部状态"
            style="width: 120px"
          >
            <el-option
              v-for="one in statusOptions"
              :key="one.value"
              :label="one.label"
              :value="one.value"
            />
          </el-select>
        </div>
        <el-button type="primary" @click="creating = true">登记项目</el-button>
      </div>
      <el-table
        v-loading="loading"
        :data="shown"
        row-key="id"
        empty-text="没有研发项目"
      >
        <el-table-column label="项目" min-width="220">
          <template #default="{ row }">
            <strong class="integration-block">{{ row.name }}</strong>
            <span class="integration-muted">{{ row.code }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">
              {{ labelOf(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="阶段" width="80">
          <template #default="{ row }">{{ labelOf(row.stage) }}</template>
        </el-table-column>
        <el-table-column label="核算方式" width="100">
          <template #default="{ row }">{{ labelOf(row.treatment) }}</template>
        </el-table-column>
        <el-table-column label="项目经理" prop="managerName" min-width="110" />
        <el-table-column label="计划" min-width="190">
          <template #default="{ row }">
            {{ row.startDate }} ～ {{ row.endDate }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="80" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openId = row.id">
              查看
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <ProjectForm
      v-if="creating"
      :people="people"
      @close="creating = false"
      @saved="created"
    />
    <ProjectDrawer
      v-if="openId"
      :id="openId"
      :key="openId"
      :people="people"
      @close="openId = 0"
      @changed="load"
    />
  </div>
</template>
