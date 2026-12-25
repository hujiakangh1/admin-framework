<script setup lang="ts">
  import { onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    getConfigList,
    setDefaultConfig,
    testConnection
  } from '@/api/integration'
  import type { ConnectionConfig, SystemType } from '@/types/integration'
  import { systemOptions } from '../labels'
  import { usePagedList } from '../usePagedList'
  import ConnectionDialog from './ConnectionDialog.vue'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationConnections' })

  const systemType = ref<SystemType>('kingdee')
  const list = usePagedList(getConfigList, () => ({
    systemType: systemType.value
  }))
  const dialogOpen = ref(false)
  const editing = ref<ConnectionConfig>()
  const testingId = ref<number>()
  const testResults = ref<Record<number, { ok: boolean; message: string }>>({})

  function openDialog(row?: ConnectionConfig) {
    editing.value = row
    dialogOpen.value = true
  }

  async function makeDefault(row: ConnectionConfig) {
    try {
      await ElMessageBox.confirm(
        `同步将改用「${row.name}」，该连接也会被启用。是否继续？`,
        '设为默认连接',
        { type: 'warning' }
      )
    } catch {
      return
    }
    const response = await setDefaultConfig({
      id: row.id,
      systemType: row.systemType
    })
    if (response.code === 0) {
      ElMessage.success('已设为默认连接')
      await list.load()
    }
  }

  async function runTest(row: ConnectionConfig) {
    testingId.value = row.id
    try {
      const response = await testConnection({
        id: row.id,
        systemType: row.systemType
      })
      if (response.code !== 0) return
      testResults.value[row.id] = response.data
      if (response.data.ok) ElMessage.success('认证成功')
      else ElMessage.error('认证未通过，详见列表中的结果')
    } catch {
      ElMessage.error('测试请求失败，请重试')
    } finally {
      testingId.value = undefined
    }
  }

  onMounted(list.load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>连接配置</h1>
      <p>
        维护金蝶云星空、领星 ERP、北森 HR 和飞书的接口连接。
        每个系统只会使用一个“启用且默认”的连接进行同步；
        凭据加密保存，页面上只显示是否已填写。
      </p>
    </div>
    <div class="gva-table-box">
      <div class="integration-toolbar">
        <el-radio-group v-model="systemType" @change="list.search">
          <el-radio-button
            v-for="option in systemOptions"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </el-radio-button>
        </el-radio-group>
        <div class="integration-toolbar__actions">
          <el-button :loading="list.loading.value" @click="list.load">
            刷新
          </el-button>
          <el-button type="primary" icon="plus" @click="openDialog()">
            新建连接
          </el-button>
        </div>
      </div>
      <el-alert
        v-if="list.error.value"
        title="连接配置加载失败，请点击刷新重试。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-table
        v-loading="list.loading.value"
        :data="list.rows.value"
        row-key="id"
        empty-text="还没有连接，点击“新建连接”开始配置。"
      >
        <el-table-column label="名称" min-width="160">
          <template #default="{ row }">
            <span>{{ row.name }}</span>
            <el-tag v-if="row.isDefault" size="small" class="integration-tag">
              默认
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column
          prop="baseUrl"
          label="接口地址"
          min-width="220"
          show-overflow-tooltip
        />
        <el-table-column
          v-if="systemType === 'kingdee'"
          prop="accountId"
          label="数据中心 ID"
          width="130"
        />
        <el-table-column label="凭据" width="190">
          <template #default="{ row }">
            <span class="integration-muted">
              {{
                [
                  row.appKey && 'AppKey',
                  row.appSecret && '密钥',
                  row.username && '用户',
                  row.password && '密码'
                ]
                  .filter(Boolean)
                  .join(' / ') || '未填写'
              }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="启用" width="80">
          <template #default="{ row }">
            <el-tag :type="row.isActive ? 'success' : 'info'" size="small">
              {{ row.isActive ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="认证测试" min-width="200">
          <template #default="{ row }">
            <span
              v-if="testResults[row.id]"
              :class="
                testResults[row.id].ok ? 'integration-ok' : 'integration-error'
              "
            >
              {{ testResults[row.id].message }}
            </span>
            <span v-else class="integration-muted">未测试</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDialog(row)">
              编辑
            </el-button>
            <el-button
              link
              type="primary"
              :loading="testingId === row.id"
              @click="runTest(row)"
            >
              测试连接
            </el-button>
            <el-button
              v-if="!row.isDefault || !row.isActive"
              link
              type="primary"
              @click="makeDefault(row)"
            >
              设为默认
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="gva-pagination">
        <el-pagination
          :current-page="list.page.value"
          :page-size="list.pageSize.value"
          :page-sizes="[10, 30, 50, 100]"
          :total="list.total.value"
          layout="total, sizes, prev, pager, next"
          @current-change="list.changePage"
          @size-change="list.changeSize"
        />
      </div>
    </div>
    <ConnectionDialog
      v-model="dialogOpen"
      :system-type="systemType"
      :config="editing"
      @saved="list.load"
    />
  </div>
</template>
