<script setup lang="ts">
  import { onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { getMappingList, saveMapping } from '@/api/integration'
  import type {
    Mapping,
    MappingListParams,
    SaveMappingPayload,
    SystemType
  } from '@/types/integration'
  import {
    formatDateTime,
    mappingTypeLabel,
    mappingTypeOptions,
    systemLabel,
    systemOptions
  } from '../labels'
  import { usePagedList } from '../usePagedList'
  import { otherSystem, typeFor } from './mappingForm'
  import '../integration.scss'

  defineOptions({ name: 'IntegrationMappings' })

  const filters = reactive({
    mappingType: '',
    sourceSystem: '',
    keyword: ''
  })
  const list = usePagedList<Mapping, MappingListParams>(getMappingList, () => ({
    ...filters
  }))

  const blankForm = (): SaveMappingPayload => ({
    mappingType: 'customer',
    sourceSystem: 'lingxing',
    sourceCode: '',
    sourceName: '',
    targetSystem: 'kingdee',
    targetCode: '',
    targetName: '',
    profileId: 'default',
    isActive: true,
    remark: ''
  })
  const dialogOpen = ref(false)
  const saving = ref(false)
  const form = ref<SaveMappingPayload>(blankForm())

  function openDialog(row?: Mapping) {
    form.value = row
      ? {
          id: row.ID,
          mappingType: row.mappingType,
          sourceSystem: row.sourceSystem,
          sourceCode: row.sourceCode,
          sourceName: row.sourceName,
          targetSystem: row.targetSystem,
          targetCode: row.targetCode,
          targetName: row.targetName,
          profileId: row.profileId || 'default',
          isActive: row.isActive,
          remark: row.remark
        }
      : blankForm()
    dialogOpen.value = true
  }

  function onSourceSystemChange(value: SystemType) {
    form.value.targetSystem = otherSystem(value)
    form.value.mappingType = typeFor(value, form.value.mappingType)
  }

  function resetFilters() {
    filters.mappingType = ''
    filters.sourceSystem = ''
    filters.keyword = ''
    void list.search()
  }

  async function submit() {
    if (!form.value.sourceCode.trim() || !form.value.targetCode.trim()) {
      ElMessage.warning('请填写来源编码和目标编码')
      return
    }
    saving.value = true
    try {
      const response = await saveMapping({
        ...form.value,
        sourceCode: form.value.sourceCode.trim(),
        targetCode: form.value.targetCode.trim()
      })
      if (response.code === 0) {
        ElMessage.success('映射已保存')
        dialogOpen.value = false
        await list.load()
      }
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      saving.value = false
    }
  }

  onMounted(list.load)
</script>

<template>
  <div class="integration-page">
    <div class="integration-heading">
      <h1>基础资料映射</h1>
      <p>
        把一个系统里的客户、物料、仓库、币别、组织等编码对应到另一个系统。同步时缺少必需的映射，该单据会以“缺少映射”失败，补齐后在同步中心重试即可。飞书审批的费用项目、供应商、部门和金蝶名称不一致时，也在这里对应，来源编码填飞书里的选项文字或名称。
      </p>
    </div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="filters" @submit.prevent="list.search">
        <el-form-item label="映射类型">
          <el-select
            v-model="filters.mappingType"
            clearable
            placeholder="全部"
            style="width: 140px"
          >
            <el-option
              v-for="option in mappingTypeOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="来源系统">
          <el-select
            v-model="filters.sourceSystem"
            clearable
            placeholder="全部"
            style="width: 140px"
          >
            <el-option
              v-for="option in systemOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="编码/名称">
          <el-input v-model="filters.keyword" clearable placeholder="关键字" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="list.search">
            查询
          </el-button>
          <el-button icon="refresh" @click="resetFilters">重置</el-button>
        </el-form-item>
      </el-form>
    </div>
    <div class="gva-table-box">
      <div class="integration-toolbar">
        <span class="integration-muted">
          不再使用的映射请编辑后关闭“启用”。
        </span>
        <el-button type="primary" icon="plus" @click="openDialog()">
          新建映射
        </el-button>
      </div>
      <el-alert
        v-if="list.error.value"
        title="映射加载失败，请点击查询重试。"
        type="error"
        :closable="false"
        class="integration-alert"
      />
      <el-table
        v-loading="list.loading.value"
        :data="list.rows.value"
        row-key="ID"
        empty-text="暂无映射"
      >
        <el-table-column label="类型" width="100">
          <template #default="{ row }">
            {{ mappingTypeLabel(row.mappingType) }}
          </template>
        </el-table-column>
        <el-table-column label="来源" min-width="200">
          <template #default="{ row }">
            <div class="integration-muted">
              {{ systemLabel(row.sourceSystem) }}
            </div>
            <span class="integration-mono">{{ row.sourceCode }}</span>
            <span v-if="row.sourceName"> · {{ row.sourceName }}</span>
          </template>
        </el-table-column>
        <el-table-column label="目标" min-width="200">
          <template #default="{ row }">
            <div class="integration-muted">
              {{ systemLabel(row.targetSystem) }}
            </div>
            <span class="integration-mono">{{ row.targetCode }}</span>
            <span v-if="row.targetName"> · {{ row.targetName }}</span>
          </template>
        </el-table-column>
        <el-table-column label="启用" width="80">
          <template #default="{ row }">
            <el-tag :type="row.isActive ? 'success' : 'info'" size="small">
              {{ row.isActive ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="170">
          <template #default="{ row }">
            {{ formatDateTime(row.UpdatedAt) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDialog(row)">
              编辑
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

    <el-dialog
      v-model="dialogOpen"
      :title="form.id ? '编辑映射' : '新建映射'"
      width="560px"
      :close-on-click-modal="false"
    >
      <el-form :model="form" label-width="100px">
        <el-form-item label="映射类型" required>
          <el-select v-model="form.mappingType" :disabled="Boolean(form.id)">
            <el-option
              v-for="option in mappingTypeOptions"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="来源系统" required>
          <el-radio-group
            v-model="form.sourceSystem"
            :disabled="Boolean(form.id)"
            @change="onSourceSystemChange"
          >
            <el-radio
              v-for="option in systemOptions"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="来源编码" required>
          <el-input v-model="form.sourceCode" :disabled="Boolean(form.id)" />
        </el-form-item>
        <el-form-item label="来源名称">
          <el-input v-model="form.sourceName" />
        </el-form-item>
        <el-form-item label="目标系统">
          <span>{{ systemLabel(form.targetSystem) }}</span>
        </el-form-item>
        <el-form-item label="目标编码" required>
          <el-input v-model="form.targetCode" />
        </el-form-item>
        <el-form-item label="目标名称">
          <el-input v-model="form.targetName" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.isActive" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" maxlength="500" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submit">
          保存
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>
