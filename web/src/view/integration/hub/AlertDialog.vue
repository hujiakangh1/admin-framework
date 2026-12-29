<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue'
  import { ElMessage } from 'element-plus'
  import {
    getAlertSetting,
    saveAlertSetting,
    testAlert
  } from '@/api/integrationAlert'
  import type { AlertSetting } from '@/types/integrationAlert'
  import { formatDateTime } from '../labels'

  defineOptions({ name: 'HubAlertDialog' })

  const open = defineModel<boolean>({ required: true })

  const setting = ref<AlertSetting>()
  const failed = ref(false)
  const busy = ref<'save' | 'test'>()
  const form = reactive({
    enabled: false,
    webhook: '',
    secret: '',
    pageUrl: ''
  })

  const webhookHint = computed(() =>
    setting.value?.hasWebhook
      ? '已保存，留空表示不修改'
      : 'https://open.feishu.cn/open-apis/bot/v2/hook/…'
  )
  // The secret belongs to one robot, so a new address starts without one.
  const secretHint = computed(() =>
    setting.value?.hasSecret && !form.webhook.trim()
      ? '已保存，留空表示不修改'
      : '机器人启用了“签名校验”时填写'
  )

  async function load() {
    setting.value = undefined
    failed.value = false
    Object.assign(form, { webhook: '', secret: '' })
    try {
      const response = await getAlertSetting()
      if (response.code !== 0) throw new Error(response.msg)
      setting.value = response.data
      form.enabled = response.data.enabled
      form.pageUrl = response.data.pageUrl || window.location.href
    } catch {
      failed.value = true
    }
  }

  watch(open, (value) => value && load())

  // Closing while a request is pending would let its reply close the next
  // dialog.
  const beforeClose = (done: () => void) => {
    if (!busy.value) done()
  }

  // The request layer shows a rejected request.
  async function send(action: 'save' | 'test') {
    if (busy.value || !setting.value) return
    busy.value = action
    try {
      const response = await (action === 'save' ? saveAlertSetting : testAlert)(
        {
          ...form
        }
      )
      if (response.code !== 0) return
      if (action === 'test') {
        ElMessage.success('测试消息已发送，请在群里查看')
        return
      }
      ElMessage.success(
        form.enabled ? '群提醒已开启' : '已保存，群提醒是关闭的'
      )
      open.value = false
    } catch {
      ElMessage.error('请求失败，请检查网络后重试')
    } finally {
      busy.value = undefined
    }
  }
</script>

<template>
  <el-dialog
    v-model="open"
    title="群提醒"
    width="min(600px, 94vw)"
    :close-on-click-modal="false"
    :before-close="beforeClose"
    destroy-on-close
  >
    <el-alert v-if="failed" type="error" :closable="false">
      设置加载失败。
      <el-button link type="primary" @click="load">重试</el-button>
    </el-alert>
    <el-form
      v-else
      v-loading="!setting"
      :model="form"
      :disabled="!setting || !!busy"
      label-width="100px"
      @submit.prevent
    >
      <p class="hub-alert__intro">
        流程或自动同步出问题时发消息到飞书群：出现时发一次，一直没处理每天再发一次，恢复后通知。消息里只有流程名称和数量。
      </p>
      <el-alert
        v-if="setting?.lastError"
        type="warning"
        :closable="false"
        class="hub-alert__error"
        :title="`${formatDateTime(setting.lastErrorAt)} ${setting.lastError}`"
      />
      <el-form-item label="开启">
        <el-switch v-model="form.enabled" aria-label="开启群提醒" />
        <span v-if="setting?.lastSentAt" class="integration-hint">
          上次发送 {{ formatDateTime(setting.lastSentAt) }}
        </span>
      </el-form-item>
      <el-form-item label="机器人地址" :required="!setting?.hasWebhook">
        <el-input
          v-model="form.webhook"
          autocomplete="off"
          aria-label="机器人地址"
          :placeholder="webhookHint"
        />
        <div class="hub-alert__hint">
          飞书群“设置 → 群机器人 → 添加机器人 → 自定义机器人”，复制 webhook
          地址。
        </div>
      </el-form-item>
      <el-form-item label="签名密钥">
        <el-input
          v-model="form.secret"
          type="password"
          show-password
          autocomplete="new-password"
          aria-label="签名密钥"
          :placeholder="secretHint"
        />
        <div class="hub-alert__hint">
          建议在机器人的安全设置里选“签名校验”。选“自定义关键词”时，关键词填“集成平台”。
        </div>
      </el-form-item>
      <el-form-item label="后台链接">
        <el-input
          v-model="form.pageUrl"
          aria-label="后台链接"
          placeholder="留空则消息里不带链接"
        />
        <div class="hub-alert__hint">附在消息末尾，默认是当前页面。</div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button
        class="hub-alert__test"
        :loading="busy === 'test'"
        :disabled="!setting || busy === 'save'"
        @click="send('test')"
      >
        发送测试消息
      </el-button>
      <el-button :disabled="!!busy" @click="open = false">取消</el-button>
      <el-button
        type="primary"
        :loading="busy === 'save'"
        :disabled="!setting || busy === 'test'"
        @click="send('save')"
      >
        保存
      </el-button>
    </template>
  </el-dialog>
</template>

<style lang="scss" scoped>
  .hub-alert__intro {
    margin: 0 0 16px;
    color: var(--el-text-color-secondary);
    font-size: 13px;
    line-height: 1.6;
  }

  .hub-alert__error {
    margin-bottom: 16px;
  }

  .hub-alert__hint {
    color: var(--el-text-color-secondary);
    font-size: 12px;
    line-height: 1.6;
  }

  .hub-alert__test {
    float: left;
  }
</style>
