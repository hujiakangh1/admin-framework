<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    getApprovalDefinition,
    saveApprovalForm
  } from '@/api/integrationApproval'
  import type {
    ApprovalDefinition,
    ApprovalDocument,
    ApprovalForm,
    ApprovalPurpose,
    ConfigField,
    FieldKind
  } from '@/types/integrationApproval'
  import {
    addField,
    changeDetail,
    detailAmountOptions,
    detailOptions,
    editForm,
    isPreset,
    kindOptions,
    isPriced,
    missingFields,
    newForm,
    removedWidgets,
    toPayload,
    totalOptions,
    type ApprovalFormDraft
  } from './approvalForm'
  import FieldTable from './FieldTable.vue'
  import TrialPanel from './TrialPanel.vue'

  const props = defineProps<{
    documents: ApprovalDocument[]
    widgetTypes: Record<string, string[]>
    row?: ApprovalForm
  }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ saved: [] }>()

  const start = () =>
    props.row ? editForm(props.row) : newForm(props.documents[0])

  const form = ref<ApprovalFormDraft>(start())
  const definition = ref<ApprovalDefinition>()
  const reading = ref(false)
  const saving = ref(false)
  // Redraws the purposes after a refused change.
  const purposeKey = ref(0)
  const blankField = () => ({
    title: '',
    key: '',
    kind: 'text' as FieldKind,
    entry: false
  })
  const adding = ref(false)
  const added = reactive(blankField())

  const document = computed(
    () =>
      props.documents.find(({ purpose }) => purpose === form.value.purpose) ??
      props.documents[0]
  )
  const widgets = computed(() => definition.value?.fields ?? [])
  const payload = computed(() => toPayload(form.value, widgets.value))
  const header = computed(() =>
    form.value.config.fields.filter(({ entry }) => !entry)
  )
  const entry = computed(() =>
    form.value.config.fields.filter((field) => field.entry)
  )
  const removed = computed(() =>
    removedWidgets(form.value.config, widgets.value, props.widgetTypes)
  )
  const missing = computed(() => missingFields(form.value.config))
  const priced = computed(() => isPriced(form.value.config))

  watch(open, (value) => {
    if (!value) return
    form.value = start()
    definition.value = undefined
    reading.value = false
    adding.value = false
    Object.assign(added, blankField())
  })

  // The fields of another approval must not be offered.
  watch(
    () => form.value.approvalCode.trim(),
    () => {
      definition.value = undefined
      reading.value = false
    }
  )

  async function readDefinition() {
    const code = form.value.approvalCode.trim()
    if (!code) {
      ElMessage.warning('请填写审批定义代码')
      return
    }
    reading.value = true
    const wanted = () => open.value && form.value.approvalCode.trim() === code
    try {
      const response = await getApprovalDefinition(code)
      if (!wanted() || response.code !== 0) return
      definition.value = response.data
      form.value.name = response.data.name
    } catch {
      if (wanted()) ElMessage.error('读取失败，请重试')
    } finally {
      if (wanted()) reading.value = false
    }
  }

  async function changePurpose(purpose: ApprovalPurpose) {
    const next = props.documents.find((item) => item.purpose === purpose)
    if (!next) return
    if (!isPreset(form.value.config, document.value)) {
      try {
        await ElMessageBox.confirm(
          '两种单据的金蝶字段不同，切换后已经选好的内容会清空。是否继续？',
          '切换用途',
          { type: 'warning' }
        )
      } catch {
        purposeKey.value += 1
        return
      }
    }
    form.value = {
      ...newForm(next),
      approvalCode: form.value.approvalCode,
      name: form.value.name
    }
  }

  const changeField = (field: ConfigField, patch: Partial<ConfigField>) =>
    Object.assign(field, patch)

  const removeField = (field: ConfigField) => {
    form.value.config.fields = form.value.config.fields.filter(
      (item) => item !== field
    )
  }

  const setDetail = (detailWidget: string) => {
    form.value.config = changeDetail(
      form.value.config,
      detailWidget ?? '',
      widgets.value
    )
  }

  function confirmField() {
    const result = addField(form.value.config, { ...added })
    if (typeof result === 'string') {
      ElMessage.warning(result)
      return
    }
    form.value.config.fields = result
    adding.value = false
    Object.assign(added, blankField())
  }

  // Closing while a save is pending would let its reply close the next dialog.
  const beforeClose = (done: () => void) => {
    if (!saving.value) done()
  }

  async function submit() {
    saving.value = true
    try {
      const response = await saveApprovalForm(payload.value)
      if (response.code === 0) {
        ElMessage.success('审批表单已保存')
        open.value = false
        emit('saved')
      }
    } catch {
      ElMessage.error('保存失败，请重试')
    } finally {
      saving.value = false
    }
  }
</script>

<template>
  <el-dialog
    v-model="open"
    :title="form.ID ? '编辑审批表单' : '新建审批表单'"
    width="960px"
    top="5vh"
    :close-on-click-modal="false"
    :before-close="beforeClose"
    destroy-on-close
  >
    <div v-loading="saving" class="approval-body">
      <el-form :model="form" label-width="110px" @submit.prevent>
        <el-form-item label="用途" required>
          <el-radio-group
            :key="purposeKey"
            :model-value="form.purpose"
            :disabled="Boolean(form.ID)"
            @update:model-value="
              (value: unknown) => changePurpose(value as ApprovalPurpose)
            "
          >
            <el-radio
              v-for="item in documents"
              :key="item.purpose"
              :value="item.purpose"
            >
              {{ item.title }}
            </el-radio>
          </el-radio-group>
          <div v-if="form.purpose === 'payment'" class="approval-note">
            只用于付给供应商等外部单位，单据类型不能用“费用报销申请”。员工报销只走报销流程，否则金蝶会生成两张付款申请单。
          </div>
          <div v-if="form.purpose === 'contract'" class="approval-note">
            一份合同生成一张销售订单，只保存、不提交。客户填统一社会信用代码或金蝶客户编码，产品填金蝶物料编码；填名称时要先补映射。
          </div>
        </el-form-item>
        <el-form-item label="审批定义代码" required>
          <div class="approval-code">
            <el-input
              v-model="form.approvalCode"
              maxlength="64"
              :disabled="Boolean(row?.startAt)"
              class="integration-mono"
            />
            <el-button :loading="reading" @click="readDefinition">
              读取表单
            </el-button>
          </div>
          <div v-if="row?.startAt" class="approval-note">
            启用过的表单不能改审批定义代码。换了审批就新建一张。
          </div>
          <div v-else class="approval-note">
            在飞书审批管理后台打开该审批的编辑页，复制网址中 definitionCode=
            后面的一段。
          </div>
        </el-form-item>
        <el-form-item label="表单名称">
          <el-input
            v-model="form.name"
            maxlength="255"
            placeholder="读取表单后自动填写"
          />
        </el-form-item>
      </el-form>

      <el-alert
        v-if="definition && !definition.active"
        title="这个审批在飞书已停用，员工不能再发起。"
        type="warning"
        :closable="false"
        class="approval-alert"
      />
      <el-alert
        v-if="removed.length"
        :title="`这些栏位已经不在飞书表单里，或类型不再合适，请重新选择：${removed.join('、')}`"
        type="warning"
        :closable="false"
        class="approval-alert"
      />
      <el-alert
        v-if="!definition"
        title="先读取表单，才能选择飞书栏位。"
        type="info"
        :closable="false"
        class="approval-alert"
      />

      <h3 class="approval-section">表头</h3>
      <p class="approval-note">
        标识是金蝶字段的名称，预设的标识和必填项还没有在你们的账套核对过，不对可以直接改。
      </p>
      <FieldTable
        :fields="header"
        :config="form.config"
        :document="document"
        :widgets="widgets"
        :widget-types="widgetTypes"
        @change="changeField"
        @remove="removeField"
      />

      <h3 class="approval-section">明细</h3>
      <div class="approval-detail">
        <label>
          金蝶明细标识
          <el-input
            v-model="form.config.entryKey"
            class="integration-mono"
            aria-label="金蝶明细标识"
          />
        </label>
        <label>
          飞书明细表
          <el-select
            :model-value="form.config.detailWidget"
            :disabled="!definition"
            clearable
            :placeholder="priced ? '必选' : '没有明细表，用主表生成一行'"
            no-data-text="没有明细表"
            aria-label="飞书明细表"
            @update:model-value="setDetail"
          >
            <el-option
              v-for="option in detailOptions(form.config, widgets)"
              :key="option.id"
              :label="option.name"
              :value="option.id"
            />
          </el-select>
        </label>
        <template v-if="form.config.detailWidget">
          <label>
            核对合计：主表总金额
            <el-select
              v-model="form.config.totalWidget"
              clearable
              :value-on-clear="''"
              :placeholder="priced ? '必选' : '不核对'"
              no-data-text="没有金额栏位"
              aria-label="主表总金额"
            >
              <el-option
                v-for="option in totalOptions(
                  form.config,
                  widgets,
                  widgetTypes
                )"
                :key="option.id"
                :label="option.name"
                :value="option.id"
              />
            </el-select>
          </label>
          <label>
            等于明细合计
            <el-select
              v-model="form.config.detailAmount"
              clearable
              :value-on-clear="''"
              placeholder="不核对"
              no-data-text="没有金额栏位"
              aria-label="明细金额"
            >
              <el-option
                v-for="option in detailAmountOptions(
                  form.config,
                  widgets,
                  widgetTypes
                )"
                :key="option.id"
                :label="option.name"
                :value="option.id"
              />
            </el-select>
          </label>
        </template>
      </div>
      <p v-if="priced" class="approval-note">
        主表总金额填含税的合同总额，会与每行“数量 ×
        含税单价”的合计核对，相差超过 0.01 元时不生成订单。税率填百分数，如 13。
      </p>
      <FieldTable
        :fields="entry"
        :config="form.config"
        :document="document"
        :widgets="widgets"
        :widget-types="widgetTypes"
        @change="changeField"
        @remove="removeField"
      />

      <div v-if="adding" class="approval-add">
        <el-input
          v-model="added.title"
          maxlength="50"
          placeholder="字段名称，如 项目"
          aria-label="新字段的名称"
        />
        <el-input
          v-model="added.key"
          maxlength="130"
          class="integration-mono"
          placeholder="标识，资料类要带点号，如 FProject.FNumber"
          aria-label="新字段的标识"
        />
        <el-select v-model="added.kind" aria-label="新字段的类型">
          <el-option
            v-for="option in kindOptions"
            :key="option.value"
            :label="option.label"
            :value="option.value"
          />
        </el-select>
        <el-radio-group v-model="added.entry">
          <el-radio :value="false">表头</el-radio>
          <el-radio :value="true">明细</el-radio>
        </el-radio-group>
        <el-button type="primary" @click="confirmField">添加</el-button>
        <el-button @click="adding = false">取消</el-button>
      </div>
      <el-button v-else link type="primary" icon="plus" @click="adding = true">
        添加金蝶字段
      </el-button>

      <p v-if="missing.length" class="approval-note approval-note--warn">
        还没有配置的必填字段：{{ missing.join('、') }}。{{
          row?.enabled
            ? '启用中的表单要补齐后才能保存。'
            : '可以先保存，补齐后才能启用。'
        }}
      </p>

      <TrialPanel
        :approval-code="payload.approvalCode"
        :config="payload.config"
      />
    </div>

    <template #footer>
      <el-button :disabled="saving" @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit">
        保存
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped lang="scss">
  // The form is long; only its body scrolls, so the buttons stay in view.
  .approval-body {
    max-height: calc(90vh - 150px);
    padding-right: 12px;
    overflow-y: auto;
  }

  .approval-code {
    display: flex;
    width: 100%;
    gap: 8px;
  }

  .approval-note {
    width: 100%;
    margin: 0 0 8px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
    line-height: 1.6;
  }

  .approval-note--warn {
    margin: 8px 0 0;
    color: var(--el-color-warning-dark-2);
  }

  .approval-alert {
    margin-bottom: 12px;
  }

  .approval-section {
    margin: 16px 0 6px;
    font-size: 15px;
    font-weight: 600;
  }

  .approval-detail {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    margin-bottom: 8px;

    label {
      display: flex;
      flex: 1 1 200px;
      flex-direction: column;
      gap: 4px;
      font-size: 13px;
    }
  }

  .approval-add {
    display: grid;
    grid-template-columns: 170px 1fr 120px auto auto auto;
    align-items: center;
    gap: 8px;
    margin-top: 8px;

    .el-button {
      margin-left: 0;
    }
  }
</style>
