<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import { saveConfig } from '@/api/integration'
  import type { ConnectionConfig, SystemType } from '@/types/integration'
  import { systemLabel } from '../labels'
  import {
    emptyForm,
    formFromConfig,
    mustReenterSecrets,
    toPayload,
    validateForm,
    type ConnectionForm
  } from './connectionForm'

  const props = defineProps<{
    systemType: SystemType
    config?: ConnectionConfig
  }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ saved: [] }>()

  const form = ref<ConnectionForm>(emptyForm(props.systemType))
  const saving = ref(false)
  const isKingdee = computed(() => form.value.systemType === 'kingdee')
  const isLingxing = computed(() => form.value.systemType === 'lingxing')
  const isBeisen = computed(() => form.value.systemType === 'beisen')
  const isFeishu = computed(() => form.value.systemType === 'feishu')
  const urlPlaceholders: Record<SystemType, string> = {
    kingdee: 'https://erp.example.com/K3Cloud（包含站点路径）',
    lingxing: 'https://openapi.lingxing.com',
    beisen: 'https://openapi.italent.cn',
    feishu: 'https://open.feishu.cn'
  }
  const secretLabels: Record<SystemType, string> = {
    kingdee: '应用密钥',
    lingxing: 'AppSecret',
    beisen: 'App Secret',
    feishu: 'App Secret'
  }
  const title = computed(
    () =>
      `${form.value.id ? '编辑' : '新建'}${systemLabel(form.value.systemType)}连接`
  )
  const reenter = computed(() => mustReenterSecrets(form.value))
  const secretsLocked = computed(
    () => form.value.preserveSecrets && form.value.hasSavedSecrets
  )

  watch(open, (value) => {
    if (value) {
      form.value = props.config
        ? formFromConfig(props.config)
        : emptyForm(props.systemType)
    }
  })

  // Changing the address can never reuse saved credentials.
  watch(reenter, (value) => {
    if (value) form.value.preserveSecrets = false
  })

  const secretPlaceholder = (field: 'appSecret' | 'username' | 'password') =>
    secretsLocked.value && form.value.savedSecrets.includes(field)
      ? '已保存（保留）'
      : form.value.savedSecrets.includes(field)
        ? '已保存，请重新填写'
        : '未填写'

  async function submit() {
    const problem = validateForm(form.value)
    if (problem) {
      ElMessage.warning(problem)
      return
    }
    saving.value = true
    try {
      const response = await saveConfig(toPayload(form.value))
      if (response.code === 0) {
        ElMessage.success('连接配置已保存')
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
    :title="title"
    width="620px"
    :close-on-click-modal="false"
    destroy-on-close
  >
    <el-form :model="form" label-width="130px">
      <el-form-item label="连接名称" required>
        <el-input
          v-model="form.name"
          maxlength="100"
          placeholder="如：金蝶正式账套"
        />
      </el-form-item>
      <el-form-item label="接口地址" required>
        <el-input
          v-model="form.baseUrl"
          :placeholder="urlPlaceholders[form.systemType]"
        />
      </el-form-item>
      <template v-if="isKingdee">
        <el-form-item label="数据中心 ID">
          <el-input v-model="form.accountId" placeholder="账套的数据中心 ID" />
        </el-form-item>
        <el-form-item label="认证方式">
          <el-radio-group v-model="form.authMode">
            <el-radio value="app">第三方应用</el-radio>
            <el-radio value="password">账号密码</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.authMode !== 'password'" label="应用 ID">
          <el-input v-model="form.appKey" placeholder="第三方应用 ID" />
        </el-form-item>
        <el-form-item label="语言 LCID">
          <el-input-number
            v-model="form.lcid"
            :min="1"
            :controls="false"
            placeholder="默认 2052"
          />
        </el-form-item>
      </template>
      <el-form-item v-else-if="isBeisen" label="App Key">
        <el-input v-model="form.appKey" placeholder="北森开放平台 App Key" />
      </el-form-item>
      <el-form-item v-else-if="isLingxing" label="AppId">
        <el-input v-model="form.appKey" placeholder="领星开放平台 AppId" />
      </el-form-item>
      <el-form-item v-else-if="isFeishu" label="App ID">
        <el-input v-model="form.appKey" placeholder="cli_ 开头的 App ID" />
      </el-form-item>

      <template v-if="isKingdee">
        <el-divider content-position="left">销售订单</el-divider>
        <el-form-item label="领星单号字段">
          <el-input
            v-model="form.externalOrderNoField"
            placeholder="如 F_ABC_LxOrderNo"
          />
          <div class="integration-hint">
            在金蝶销售订单上新增的文本字段标识，用于按领星单号防止重复建单；同步销售订单前必须填写。
          </div>
        </el-form-item>
        <el-form-item label="单据类型">
          <el-input
            v-model="form.salesOrderBillType"
            placeholder="默认 XSDD01_SYS（标准销售订单）"
          />
        </el-form-item>
        <el-form-item label="销售员编码">
          <el-input v-model="form.salerNumber" placeholder="可留空" />
        </el-form-item>
        <el-form-item label="销售部门编码">
          <el-input v-model="form.saleDeptNumber" placeholder="可留空" />
        </el-form-item>
        <el-form-item label="税率(%)">
          <el-input-number
            v-model="form.taxRate"
            :min="0"
            :max="100"
            :controls="false"
            placeholder="默认 0"
          />
        </el-form-item>
        <el-divider content-position="left">基础资料</el-divider>
        <el-form-item label="使用组织编码">
          <el-input v-model="form.useOrgNumber" placeholder="可留空" />
          <div class="integration-hint">
            留空则查询全部组织，同一编码取最近修改的一条。
          </div>
        </el-form-item>
        <el-divider content-position="left">北森同步</el-divider>
        <el-form-item label="北森 ID 字段">
          <el-input
            v-model="form.beisenIdField"
            placeholder="如 F_ABC_BeisenId"
          />
          <div class="integration-hint">
            金蝶部门、岗位、员工、任岗表单上保存北森 ID
            的自定义字段标识，四个表单须相同。不同步北森时留空。
          </div>
        </el-form-item>
        <el-divider content-position="left">飞书审批</el-divider>
        <el-form-item label="飞书审批编号字段">
          <el-input
            v-model="form.approvalNoField"
            placeholder="如 F_ABC_FeishuNo"
          />
          <div class="integration-hint">
            费用报销单、付款申请单和销售订单上保存飞书审批编号的文本字段标识，用到的单据须相同，长度至少
            100。不用飞书审批时留空。
          </div>
        </el-form-item>
        <el-divider content-position="left">接口调用</el-divider>
        <el-form-item label="每日调用上限">
          <el-input-number
            v-model="form.dailyCallLimit"
            :min="1"
            :precision="0"
            :controls="false"
            placeholder="默认 100000"
          />
          <div class="integration-hint">
            达到 70% 时在“流程任务”页面提醒，不会停止调用。
          </div>
        </el-form-item>
      </template>
      <template v-else-if="isBeisen">
        <el-divider content-position="left">同步范围</el-divider>
        <el-form-item label="根组织 ID" required>
          <el-input v-model="form.rootOrgId" placeholder="如 900100000" />
          <div class="integration-hint">
            一般是 900 加租户 ID，可在北森后台查看。
          </div>
        </el-form-item>
        <el-form-item label="雇佣类型">
          <el-input v-model="form.employTypes" placeholder="默认 0,2" />
          <div class="integration-hint">
            默认 0,2（内部员工、实习生）。取值以 hr-check --probe 的结果为准。
          </div>
        </el-form-item>
      </template>
      <template v-else-if="isLingxing">
        <el-divider content-position="left">订单拉取</el-divider>
        <el-form-item label="首次回看小时数">
          <el-input-number
            v-model="form.initialLookbackHours"
            :min="1"
            :max="720"
            :precision="0"
            :controls="false"
            placeholder="默认 24"
          />
          <div class="integration-hint">
            还没有同步进度且未指定时间范围时，第一次拉取往前看的小时数。
          </div>
        </el-form-item>
      </template>

      <el-divider content-position="left">凭据</el-divider>
      <el-form-item v-if="form.hasSavedSecrets" label="已保存的凭据">
        <el-checkbox v-model="form.preserveSecrets" :disabled="reenter">
          保留不变
        </el-checkbox>
        <div v-if="reenter" class="integration-hint integration-hint--warn">
          接口地址已修改，必须重新填写全部凭据。
        </div>
        <div v-else-if="!form.preserveSecrets" class="integration-hint">
          取消保留后，需要重新填写所有已保存的凭据。
        </div>
      </el-form-item>
      <el-form-item :label="secretLabels[form.systemType]">
        <el-input
          v-model="form.appSecret"
          type="password"
          show-password
          autocomplete="new-password"
          :disabled="secretsLocked"
          :placeholder="secretPlaceholder('appSecret')"
        />
        <div v-if="isFeishu" class="integration-hint">
          “测试连接”只检查 App ID 和 App Secret，不检查审批和通讯录权限。
        </div>
      </el-form-item>
      <template v-if="isKingdee">
        <el-form-item label="集成用户">
          <el-input
            v-model="form.username"
            autocomplete="off"
            :disabled="secretsLocked"
            :placeholder="secretPlaceholder('username')"
          />
        </el-form-item>
        <el-form-item v-if="form.authMode === 'password'" label="密码">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            autocomplete="new-password"
            :disabled="secretsLocked"
            :placeholder="secretPlaceholder('password')"
          />
        </el-form-item>
      </template>

      <el-divider content-position="left">状态</el-divider>
      <el-form-item label="启用">
        <el-switch v-model="form.isActive" />
      </el-form-item>
      <el-form-item label="设为默认">
        <el-switch v-model="form.isDefault" />
        <span class="integration-hint">同步只使用启用的默认连接</span>
      </el-form-item>
      <el-form-item label="备注">
        <el-input v-model="form.remark" type="textarea" maxlength="500" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit"
        >保存</el-button
      >
    </template>
  </el-dialog>
</template>
