<script setup lang="ts">
  import type {
    ApprovalConfig,
    ApprovalDocument,
    ConfigField,
    FieldKind,
    FieldSource,
    Widget
  } from '@/types/integrationApproval'
  import {
    changeSource,
    isCustom,
    kindLabel,
    sourceOptions,
    widgetOptions
  } from './approvalForm'

  defineProps<{
    fields: ConfigField[]
    config: ApprovalConfig
    document: ApprovalDocument
    widgets: Widget[]
    widgetTypes: Record<string, string[]>
  }>()
  const emit = defineEmits<{
    change: [field: ConfigField, patch: Partial<ConfigField>]
    remove: [field: ConfigField]
  }>()

  const automatic: Partial<Record<FieldSource, string>> = {
    approval: '自动取得',
    applicant_department: '按金蝶任岗自动取得'
  }

  const fixedHints: Partial<Record<FieldKind, string>> = {
    code: '金蝶里的编码',
    rate: '百分数，如 13'
  }

  const setSource = (field: ConfigField, source: FieldSource) =>
    emit('change', field, changeSource(field, source))
</script>

<template>
  <el-table :data="fields" size="small" empty-text="没有字段">
    <el-table-column label="金蝶字段" width="170">
      <template #default="{ row }">
        {{ row.title }}
        <span class="integration-muted">{{ kindLabel(row.kind) }}</span>
      </template>
    </el-table-column>
    <el-table-column label="标识" width="220">
      <template #default="{ row }">
        <el-input
          :model-value="row.key"
          class="integration-mono"
          :aria-label="`${row.title}的标识`"
          @update:model-value="(key: string) => emit('change', row, { key })"
        />
      </template>
    </el-table-column>
    <el-table-column label="必填" width="60" align="center">
      <template #default="{ row }">
        <el-checkbox
          :model-value="row.required"
          :aria-label="`${row.title}必填`"
          @update:model-value="
            (required: unknown) =>
              emit('change', row, { required: Boolean(required) })
          "
        />
      </template>
    </el-table-column>
    <el-table-column label="来源" width="150">
      <template #default="{ row }">
        <el-select
          :model-value="row.source"
          :empty-values="[null, undefined]"
          :aria-label="`${row.title}的来源`"
          @update:model-value="(source: FieldSource) => setSource(row, source)"
        >
          <el-option
            v-for="option in sourceOptions(row.kind)"
            :key="option.value"
            :label="option.label"
            :value="option.value"
          />
        </el-select>
      </template>
    </el-table-column>
    <el-table-column label="取值" min-width="200">
      <template #default="{ row }">
        <el-select
          v-if="row.source === 'widget'"
          :model-value="row.value"
          filterable
          placeholder="选择飞书栏位"
          no-data-text="没有合适的栏位，请先读取表单"
          :aria-label="`${row.title}的飞书栏位`"
          @update:model-value="
            (value: string) => emit('change', row, { value })
          "
        >
          <el-option
            v-for="option in widgetOptions(row, config, widgets, widgetTypes)"
            :key="option.id"
            :label="option.column ? `${option.name}（明细）` : option.name"
            :value="option.id"
          />
        </el-select>
        <el-select
          v-else-if="row.source === 'fixed' && row.kind === 'bool'"
          :model-value="row.value"
          :aria-label="`${row.title}的值`"
          @update:model-value="
            (value: string) => emit('change', row, { value })
          "
        >
          <el-option label="是" value="true" />
          <el-option label="否" value="false" />
        </el-select>
        <el-input
          v-else-if="row.source === 'fixed'"
          :model-value="row.value"
          :placeholder="fixedHints[row.kind as FieldKind] ?? '固定内容'"
          :aria-label="`${row.title}的值`"
          @update:model-value="
            (value: string) => emit('change', row, { value })
          "
        />
        <span v-else class="integration-muted">
          {{ automatic[row.source as FieldSource] ?? '—' }}
        </span>
      </template>
    </el-table-column>
    <el-table-column width="60" align="center">
      <template #default="{ row }">
        <el-button
          v-if="isCustom(row, document)"
          link
          type="primary"
          :aria-label="`移除${row.title}`"
          @click="emit('remove', row)"
        >
          移除
        </el-button>
      </template>
    </el-table-column>
  </el-table>
</template>
