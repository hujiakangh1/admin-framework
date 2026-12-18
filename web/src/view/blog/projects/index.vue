<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import * as api from '@/api/blog/admin'
  import type { AdminGitHubProject, GitHubSyncStatus } from '@/types/blog'
  import {
    formatCount,
    platformLabel,
    summarizeSyncAll,
    syncStatusLabel
  } from '@/utils/githubProjects'
  import ProjectFormDialog from '../components/ProjectFormDialog.vue'
  import '@/style/blog-admin.scss'
  defineOptions({ name: 'BlogProject' })
  const maxProjects = 30
  const rows = ref<AdminGitHubProject[]>([])
  const loading = ref(false)
  const error = ref(false)
  const busy = ref(false)
  const syncingId = ref<number>()
  // Sync-all runs in the background; while it does, poll the list so the
  // table updates and a summary can be shown once it ends.
  const syncAllRunning = ref(false)
  const pollInterval = 3000
  const pollLimit = 15 * 60 * 1000
  let pollTimer: ReturnType<typeof setTimeout> | undefined
  let pollDeadline = 0
  let announce = false
  let unmounted = false
  const editOpen = ref(false)
  const selected = ref<AdminGitHubProject>()
  const full = computed(() => rows.value.length >= maxProjects)
  const tagType: Record<
    GitHubSyncStatus,
    'success' | 'info' | 'warning' | 'danger'
  > = { ok: 'success', pending: 'info', not_found: 'warning', failed: 'danger' }
  async function load(quiet = false) {
    if (!quiet) loading.value = true
    error.value = false
    try {
      const response = await api.getAdminProjects({ page: 1, pageSize: 100 })
      if (response.code !== 0) throw new Error()
      rows.value = response.data.list ?? []
      syncAllRunning.value = !!response.data.syncAllRunning
      if (syncAllRunning.value) schedulePoll()
    } catch {
      error.value = true
    } finally {
      if (!quiet) loading.value = false
    }
  }
  function stopPolling() {
    clearTimeout(pollTimer)
    pollTimer = undefined
  }
  function schedulePoll() {
    if (pollTimer || unmounted) return
    if (!pollDeadline) pollDeadline = Date.now() + pollLimit
    pollTimer = setTimeout(poll, pollInterval)
  }
  async function poll() {
    pollTimer = undefined
    await load(true)
    if (unmounted || error.value) {
      pollDeadline = 0
      announce = false
      return
    }
    if (syncAllRunning.value) {
      if (Date.now() < pollDeadline) return
      stopPolling()
      pollDeadline = 0
      if (announce) ElMessage.info('同步仍在进行，请稍后刷新查看结果')
      announce = false
      return
    }
    pollDeadline = 0
    if (!announce) return
    announce = false
    const summary = summarizeSyncAll(rows.value)
    ElMessage({ type: summary.type, message: summary.message, duration: 5000 })
  }
  function edit(row?: AdminGitHubProject) {
    selected.value = row
    editOpen.value = true
  }
  async function sync(row: AdminGitHubProject) {
    if (busy.value) return
    busy.value = true
    syncingId.value = row.id
    try {
      const response = await api.syncProject(row.id)
      if (response.code === 0) {
        const message = syncStatusLabel(
          response.data.syncStatus,
          response.data.syncError,
          response.data.platform
        )
        if (response.data.syncStatus === 'ok') ElMessage.success(message)
        else ElMessage.warning(message)
        await load()
      }
    } catch {
      ElMessage.error('同步请求失败，请重试')
    } finally {
      busy.value = false
      syncingId.value = undefined
    }
  }
  async function syncAll() {
    if (busy.value) return
    busy.value = true
    try {
      const response = await api.syncAllProjects()
      if (response.code === 0) ElMessage.success('已开始同步，完成后会提示结果')
      // Also covers a sync-all that was already running (e.g. the timer):
      // either way, report the result when it ends.
      announce = true
      await load(true)
    } catch {
      ElMessage.error('同步请求失败，请重试')
    } finally {
      busy.value = false
    }
  }
  async function remove(row: AdminGitHubProject) {
    try {
      await ElMessageBox.confirm(
        `删除「${row.owner}/${row.name}」后，公开网站不再展示该项目。是否继续？`,
        '删除开源项目',
        { type: 'warning' }
      )
    } catch {
      return
    }
    if (busy.value) return
    busy.value = true
    try {
      const response = await api.deleteProject(row.id)
      if (response.code === 0) {
        ElMessage.success('已删除')
        await load()
      }
    } catch {
      ElMessage.error('删除失败，请重试')
    } finally {
      busy.value = false
    }
  }
  const date = (value: string | null) =>
    value ? new Date(value).toLocaleString('zh-CN') : '—'
  onMounted(() => load())
  onBeforeUnmount(() => {
    unmounted = true
    stopPolling()
  })
</script>
<template>
  <div class="blog-admin">
    <div class="blog-admin-heading">
      <div>
        <h1>开源项目</h1>
        <p>
          填写自己的 GitHub 或 Gitee 仓库，Star、语言等数据每 6
          小时自动同步一次。
        </p>
      </div>
      <a href="/projects" target="_blank" rel="noopener noreferrer"
        >查看公开页面 ↗</a
      >
    </div>
    <div class="gva-table-box">
      <div class="blog-toolbar">
        <el-tooltip
          :disabled="!full"
          :content="`最多 ${maxProjects} 个项目，请先删除不再展示的项目`"
        >
          <span>
            <el-button type="primary" :disabled="busy || full" @click="edit()"
              >新增项目</el-button
            >
          </span>
        </el-tooltip>
        <el-button
          :loading="syncAllRunning"
          :disabled="busy || !rows.length"
          @click="syncAll"
          >{{ syncAllRunning ? '同步中…' : '全部同步' }}</el-button
        >
        <el-button :loading="loading" @click="load()">刷新</el-button>
      </div>
      <el-alert
        v-if="error"
        title="开源项目加载失败，请点击刷新重试。"
        type="error"
        :closable="false"
      />
      <el-table
        v-loading="loading"
        :data="rows"
        row-key="id"
        empty-text="还没有项目，点击「新增项目」添加第一个仓库。"
      >
        <el-table-column label="仓库" min-width="180">
          <template #default="{ row }">
            <el-tag size="small" type="info" class="project-platform-tag">{{
              platformLabel(row.platform)
            }}</el-tag>
            <a :href="row.url" target="_blank" rel="noopener noreferrer"
              >{{ row.owner }}/{{ row.name }} ↗</a
            >
          </template>
        </el-table-column>
        <el-table-column label="同步状态" width="200">
          <template #default="{ row }">
            <el-tooltip
              :content="`最近尝试：${date(row.lastAttemptAt)}`"
              placement="top"
            >
              <el-tag :type="tagType[row.syncStatus as GitHubSyncStatus]">{{
                syncStatusLabel(row.syncStatus, row.syncError, row.platform)
              }}</el-tag>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column label="简介" min-width="160" show-overflow-tooltip>
          <template #default="{ row }">{{
            row.customDescription || row.githubDescription || '—'
          }}</template>
        </el-table-column>
        <el-table-column label="Star" width="80">
          <template #default="{ row }">{{ formatCount(row.stars) }}</template>
        </el-table-column>
        <el-table-column label="语言" width="90">
          <template #default="{ row }">{{ row.language || '—' }}</template>
        </el-table-column>
        <el-table-column label="公开" width="70">
          <template #default="{ row }">{{
            row.isPublic ? '是' : '否'
          }}</template>
        </el-table-column>
        <el-table-column label="精选" width="70">
          <template #default="{ row }">{{
            row.featured ? '是' : '否'
          }}</template>
        </el-table-column>
        <el-table-column prop="sortOrder" label="排序" width="70" />
        <el-table-column label="最近成功同步" width="170">
          <template #default="{ row }">{{ date(row.syncedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" :disabled="busy" @click="edit(row)"
              >编辑</el-button
            >
            <el-button
              link
              type="primary"
              :disabled="busy"
              :loading="syncingId === row.id"
              @click="sync(row)"
              >立即同步</el-button
            >
            <el-button link type="danger" :disabled="busy" @click="remove(row)"
              >删除</el-button
            >
          </template>
        </el-table-column>
      </el-table>
    </div>
    <ProjectFormDialog v-model="editOpen" :item="selected" @saved="load" />
  </div>
</template>
