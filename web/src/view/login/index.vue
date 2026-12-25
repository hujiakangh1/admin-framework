<template>
  <div class="login-page">
    <aside class="brand-panel">
      <div class="brand-grid" aria-hidden="true"></div>

      <div class="brand-head">
        <img src="@/assets/runtolog.png" alt="" class="brand-logo" />
        <span class="brand-name">{{ t('login.systemTitle') }}</span>
      </div>

      <div class="brand-body">
        <h1 class="brand-title">{{ t('login.brandHeadline') }}</h1>
        <ul class="brand-points">
          <li v-for="point in brandPoints" :key="point">{{ point }}</li>
        </ul>
      </div>
    </aside>

    <main class="auth-panel">
      <div class="page-tools">
        <LangSwitcher />
      </div>

      <div class="auth-center">
        <section class="auth-card" aria-labelledby="login-card-title">
          <header class="card-header">
            <h2 id="login-card-title" class="card-title">
              {{ t('login.signIn') }}
            </h2>
            <p class="card-subtitle">{{ t('login.signInDesc') }}</p>
          </header>

          <div
            v-if="notice"
            class="form-notice"
            :class="`is-${notice.type}`"
            role="alert"
          >
            <el-icon class="notice-icon"
              ><component :is="noticeIcon"
            /></el-icon>
            <div class="notice-text">
              <p class="notice-title">{{ noticeTitle }}</p>
              <p v-if="notice.detailKey" class="notice-detail">
                {{ t(notice.detailKey) }}
              </p>
            </div>
          </div>

          <el-form
            ref="loginForm"
            :model="loginFormData"
            :rules="rules"
            :disabled="loading"
            :validate-on-rule-change="false"
            label-position="top"
            hide-required-asterisk
            class="login-form"
            @submit.prevent="submitForm"
            @keydown="syncCapsLock"
            @keyup="syncCapsLock"
          >
            <el-form-item :label="t('login.username')" prop="username">
              <el-input
                ref="usernameInput"
                v-model="loginFormData.username"
                :placeholder="t('login.usernamePlaceholder')"
                prefix-icon="User"
                autocomplete="username"
                name="username"
                @input="loginForm?.clearValidate('username')"
              />
            </el-form-item>

            <el-form-item :label="t('login.password')" prop="password">
              <el-input
                ref="passwordInput"
                v-model="loginFormData.password"
                type="password"
                show-password
                :placeholder="t('login.passwordPlaceholder')"
                prefix-icon="Lock"
                autocomplete="current-password"
                name="password"
                @input="loginForm?.clearValidate('password')"
              />
              <p v-if="capsLockOn" class="field-hint is-warning" role="status">
                <el-icon><WarningFilled /></el-icon>
                {{ t('login.capsLockOn') }}
              </p>
            </el-form-item>

            <el-form-item
              v-if="captchaVisible"
              :label="t('login.captcha')"
              prop="captcha"
            >
              <div class="captcha-row">
                <el-input
                  ref="captchaInput"
                  v-model="loginFormData.captcha"
                  :placeholder="t('login.captchaPlaceholder')"
                  :maxlength="captchaRequiredLength || undefined"
                  prefix-icon="CircleCheck"
                  autocomplete="off"
                  inputmode="numeric"
                  name="captcha"
                  class="captcha-input"
                  @input="loginForm?.clearValidate('captcha')"
                />
                <button
                  type="button"
                  class="captcha-image"
                  :class="`is-${captchaState}`"
                  :disabled="loading || captchaState === 'loading'"
                  :aria-label="t('login.refreshCaptchaAria')"
                  :title="t('login.refreshCaptchaAria')"
                  @click="loadCaptcha"
                >
                  <img
                    v-if="captchaState === 'ready' && picPath"
                    :src="picPath"
                    alt=""
                  />
                  <span v-else-if="captchaState === 'failed'">
                    {{ t('login.captchaLoadFailed') }}
                  </span>
                  <span v-else>{{ t('login.captchaLoading') }}</span>
                </button>
              </div>
              <div class="field-hint captcha-meta">
                <span>
                  {{
                    captchaState === 'ready'
                      ? t('login.captchaValidity', {
                          minutes: CAPTCHA_TTL_MINUTES
                        })
                      : ''
                  }}
                </span>
                <button
                  type="button"
                  class="text-btn"
                  :disabled="loading || captchaState === 'loading'"
                  @click="loadCaptcha"
                >
                  <el-icon><Refresh /></el-icon>
                  {{ t('login.refreshCaptcha') }}
                </button>
              </div>
            </el-form-item>

            <el-button
              type="primary"
              native-type="submit"
              class="submit-btn"
              :loading="loading"
            >
              {{ loading ? t('login.signingIn') : t('login.loginBtn') }}
            </el-button>
          </el-form>

          <div class="aux-links">
            <button type="button" class="text-btn" @click="showForgotPassword">
              {{ t('login.forgotPwd') }}
            </button>
            <button
              v-if="isDev"
              type="button"
              class="text-btn is-muted"
              @click="checkInit"
            >
              {{ t('login.goInit') }}
            </button>
          </div>
        </section>
      </div>

      <footer class="page-footer">
        <p>{{ t('login.accessNotice') }}</p>
        <p>
          {{
            t('login.copyright', {
              year: currentYear,
              name: t('login.systemTitle')
            })
          }}
        </p>
      </footer>
    </main>
  </div>
</template>

<script setup lang="ts">
  import { captcha } from '@/api/user'
  import { checkDB } from '@/api/initdb'
  import {
    computed,
    nextTick,
    onBeforeUnmount,
    onMounted,
    reactive,
    ref,
    watch
  } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { FormInstance, FormRules, InputInstance } from 'element-plus'
  import {
    CircleCloseFilled,
    InfoFilled,
    Refresh,
    WarningFilled
  } from '@element-plus/icons-vue'
  import { useRouter } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import { isDev } from '@/utils/env'
  import { useI18n } from 'vue-i18n'
  import LangSwitcher from '@/components/LangSwitcher.vue'
  import type { LoginOutcome } from '@/types/user'

  defineOptions({
    name: 'Login'
  })

  // 服务端使用 base64Captcha.DefaultMemStore，验证码默认 10 分钟过期。
  const CAPTCHA_TTL_MINUTES = 10
  const CAPTCHA_REFRESH_MS = (CAPTCHA_TTL_MINUTES * 60 - 30) * 1000

  type NoticeType = 'error' | 'warning' | 'info'
  type CaptchaState = 'loading' | 'ready' | 'failed'

  interface LoginFormData {
    username: string
    password: string
    captcha: string
    captchaId: string
    openCaptcha: boolean
  }

  // 保存文案键而不是译文，切换语言后已显示的提示会一起更新。
  interface Notice {
    type: NoticeType
    titleKey?: string
    /** 服务端原文，仅用于没有对应文案键的失败 */
    title?: string
    detailKey?: string
  }

  type FormValidator = (
    _rule: unknown,
    _value: string,
    _callback: (_error?: Error) => void
  ) => void

  const { t, locale } = useI18n()
  const router = useRouter()
  const userStore = useUserStore()

  const loading = ref(false)
  const capsLockOn = ref(false)
  const notice = ref<Notice | null>(null)
  const picPath = ref('')
  const captchaState = ref<CaptchaState>('loading')
  const captchaVisible = ref(false)
  const captchaRequiredLength = ref(6)
  const currentYear = new Date().getFullYear()

  const loginForm = ref<FormInstance>()
  const usernameInput = ref<InputInstance>()
  const passwordInput = ref<InputInstance>()
  const captchaInput = ref<InputInstance>()

  const loginFormData = reactive<LoginFormData>({
    username: isDev ? 'admin' : '',
    password: '',
    captcha: '',
    captchaId: '',
    openCaptcha: false
  })

  const brandPoints = computed(() => [
    t('login.brandPointAccess'),
    t('login.brandPointProgress'),
    t('login.brandPointAudit')
  ])

  const noticeIcon = computed(() => {
    if (notice.value?.type === 'error') return CircleCloseFilled
    if (notice.value?.type === 'warning') return WarningFilled
    return InfoFilled
  })

  const noticeTitle = computed(
    () =>
      notice.value?.title || t(notice.value?.titleKey ?? 'login.loginFailed')
  )

  const checkUsername: FormValidator = (_rule, value, callback) => {
    if (!value) {
      return callback(new Error(t('login.usernameRequired')))
    }
    if (value.length < 5) {
      return callback(new Error(t('login.invalidUsername')))
    }
    callback()
  }

  const checkPassword: FormValidator = (_rule, value, callback) => {
    if (!value) {
      return callback(new Error(t('login.passwordRequired')))
    }
    if (value.length < 6) {
      return callback(new Error(t('login.invalidPassword')))
    }
    callback()
  }

  const checkCaptcha: FormValidator = (_rule, value, callback) => {
    if (!loginFormData.openCaptcha) {
      return callback()
    }
    const sanitizedValue = (value || '').replace(/\s+/g, '')
    if (!sanitizedValue) {
      return callback(new Error(t('login.captchaPlaceholder')))
    }
    if (!/^\d+$/.test(sanitizedValue)) {
      return callback(new Error(t('login.captchaMustBeNumber')))
    }
    if (sanitizedValue.length < captchaRequiredLength.value) {
      return callback(
        new Error(
          t('login.captchaLengthError', { length: captchaRequiredLength.value })
        )
      )
    }
    if (sanitizedValue !== value) {
      loginFormData.captcha = sanitizedValue
    }
    callback()
  }

  // 只在提交时校验：失焦时弹出的报错会顶开下方内容，让正在进行的点击落空。
  const rules: FormRules<LoginFormData> = {
    username: [{ validator: checkUsername, trigger: 'submit' }],
    password: [{ validator: checkPassword, trigger: 'submit' }],
    captcha: [{ validator: checkCaptcha, trigger: 'submit' }]
  }

  let captchaTimer: ReturnType<typeof setTimeout> | null = null
  const clearCaptchaTimer = () => {
    if (captchaTimer) {
      clearTimeout(captchaTimer)
      captchaTimer = null
    }
  }

  const requestCaptcha = async () => {
    clearCaptchaTimer()
    captchaState.value = 'loading'
    try {
      const res = await captcha()
      if (res.code !== 0) {
        throw new Error(res.msg)
      }
      captchaRequiredLength.value = Number(res.data?.captchaLength) || 0
      picPath.value = res.data?.picPath || ''
      loginFormData.captchaId = res.data?.captchaId || ''
      loginFormData.openCaptcha = Boolean(res.data?.openCaptcha)
      loginFormData.captcha = ''
      captchaVisible.value = loginFormData.openCaptcha
      captchaState.value = 'ready'
      if (loginFormData.openCaptcha) {
        captchaTimer = setTimeout(loadCaptcha, CAPTCHA_REFRESH_MS)
      }
    } catch (error) {
      console.error('captcha error:', error)
      captchaState.value = 'failed'
      // 此时还不知道是否需要验证码，先露出入口供用户重试。
      captchaVisible.value = true
    }
  }

  let captchaRequest: Promise<void> | null = null
  const loadCaptcha = () => {
    captchaRequest ??= requestCaptcha().finally(() => {
      captchaRequest = null
    })
    return captchaRequest
  }

  const syncCapsLock = (event: Event | KeyboardEvent) => {
    if ('getModifierState' in event) {
      capsLockOn.value = event.getModifierState('CapsLock')
    }
  }

  const failureNotices: Partial<Record<string, Notice>> = {
    captcha_invalid: { type: 'error', titleKey: 'login.invalidCaptcha' },
    invalid_credentials: {
      type: 'error',
      titleKey: 'login.invalidUsernameOrPassword'
    },
    // 账号被停用属于锁定类状态，用琥珀色提示，与凭证错误区分。
    user_disabled: { type: 'warning', titleKey: 'login.userDisabled' },
    network: { type: 'error', titleKey: 'login.networkError' },
    timeout: { type: 'error', titleKey: 'login.timeoutError' },
    entry: { type: 'error', titleKey: 'login.entryFailed' },
    'no-home': { type: 'warning', titleKey: 'login.noHomePage' }
  }

  const describeFailure = (outcome: LoginOutcome): Notice => ({
    ...(failureNotices[outcome.rejection ?? outcome.reason ?? ''] ?? {
      type: 'error',
      title: outcome.message
    })
  })

  const focusAfterFailure = (outcome: LoginOutcome) => {
    if (outcome.rejection === 'captcha_invalid') {
      captchaInput.value?.focus()
    } else if (outcome.rejection === 'invalid_credentials') {
      loginFormData.password = ''
      passwordInput.value?.focus()
    }
  }

  // 验证码未就绪时不能提交：服务端只会回“验证码错误”，用户却看不到输入框。
  const ensureCaptcha = async () => {
    if (captchaState.value === 'ready') return true
    loading.value = true
    try {
      await loadCaptcha()
    } finally {
      loading.value = false
    }
    await nextTick()
    captchaInput.value?.focus()
    return (captchaState.value as CaptchaState) === 'ready'
  }

  const submitForm = async () => {
    if (loading.value) return

    notice.value = null
    if (!(await ensureCaptcha())) {
      notice.value = { type: 'error', titleKey: 'login.captchaUnavailable' }
      return
    }
    const valid = await loginForm.value?.validate().catch(() => false)
    if (!valid) return

    loading.value = true
    let outcome: LoginOutcome
    try {
      outcome = await userStore.LoginIn(loginFormData)
    } finally {
      loading.value = false
    }
    if (outcome.ok) return

    const captchaWasOpen = loginFormData.openCaptcha
    const failure = describeFailure(outcome)
    await loadCaptcha()
    if (!captchaWasOpen && loginFormData.openCaptcha) {
      failure.detailKey = 'login.captchaRequiredNotice'
    }
    notice.value = failure
    focusAfterFailure(outcome)
  }

  const showForgotPassword = () => {
    notice.value = { type: 'info', titleKey: 'login.forgotPwdTip' }
  }

  const checkInit = async () => {
    const res = await checkDB()
    if (res.code === 0) {
      if (res.data?.needInit) {
        userStore.NeedInit()
        await router.push({ name: 'Init' })
      } else {
        ElMessage({
          type: 'info',
          message: t('login.dbAlreadyConfigured')
        })
      }
    }
  }

  // 字段报错保存的是译文，切换语言后清掉，下次提交按新语言显示。
  watch(locale, () => loginForm.value?.clearValidate())

  onMounted(async () => {
    loadCaptcha()
    // 等输入框挂好焦点监听后再聚焦，否则不显示聚焦外圈。
    await nextTick()
    if (loginFormData.username) {
      passwordInput.value?.focus()
    } else {
      usernameInput.value?.focus()
    }
  })

  onBeforeUnmount(clearCaptchaTimer)
</script>

<style lang="scss" scoped>
  .login-page {
    /* 品牌与语义色 */
    --lg-primary: #2563eb;
    --lg-primary-hover: #1d4ed8;
    --lg-primary-active: #1e40af;
    --lg-ring: rgba(37, 99, 235, 0.2);
    --lg-danger: #dc2626;
    --lg-danger-ring: rgba(220, 38, 38, 0.16);
    --lg-danger-bg: #fef2f2;
    --lg-danger-line: #fecaca;
    --lg-danger-ink: #b91c1c;
    --lg-warning-bg: #fffbeb;
    --lg-warning-line: #fde68a;
    --lg-warning-ink: #b45309;
    --lg-info-bg: #eff6ff;
    --lg-info-line: #bfdbfe;
    --lg-info-ink: #1d4ed8;

    /* 亮色画布与表单卡片 */
    --lg-canvas: #f8fafc;
    --lg-surface: #ffffff;
    --lg-line: #e2e8f0;
    --lg-field-line: #cbd5e1;
    --lg-field-hover: #94a3b8;
    --lg-field-bg: #ffffff;
    --lg-disabled-bg: #f1f5f9;
    --lg-ink: #0f172a;
    --lg-ink-2: #475569;
    --lg-ink-3: #64748b;
    --lg-placeholder: #94a3b8;
    --lg-card-shadow:
      0 1px 2px rgba(15, 23, 42, 0.04), 0 12px 32px rgba(15, 23, 42, 0.06);

    /* 深色品牌区 */
    --lg-brand-from: #0f172a;
    --lg-brand-to: #15274a;
    --lg-brand-ink: #f1f5f9;
    --lg-brand-ink-2: #cbd5e1;
    --lg-brand-ink-3: #94a3b8;
    --lg-brand-line: rgba(148, 163, 184, 0.18);

    /* #app 不滚动，矮窗口下由登录页自己滚动；网格行随内容增高，品牌区背景不断开 */
    display: grid;
    grid-template-columns: 58% minmax(0, 1fr);
    width: 100%;
    height: 100vh;
    height: 100dvh;
    overflow-y: auto;
    background: var(--lg-canvas);
    color: var(--lg-ink);
    font-family:
      Inter,
      -apple-system,
      BlinkMacSystemFont,
      'PingFang SC',
      'Microsoft YaHei',
      'Segoe UI',
      'Helvetica Neue',
      sans-serif;
    -webkit-font-smoothing: antialiased;
  }

  html.dark .login-page {
    --lg-primary: #3b82f6;
    --lg-primary-hover: #60a5fa;
    --lg-primary-active: #2563eb;
    --lg-ring: rgba(59, 130, 246, 0.28);
    --lg-danger: #f87171;
    --lg-danger-ring: rgba(248, 113, 113, 0.2);
    --lg-danger-bg: rgba(127, 29, 29, 0.28);
    --lg-danger-line: rgba(248, 113, 113, 0.35);
    --lg-danger-ink: #fca5a5;
    --lg-warning-bg: rgba(120, 53, 15, 0.3);
    --lg-warning-line: rgba(251, 191, 36, 0.35);
    --lg-warning-ink: #fcd34d;
    --lg-info-bg: rgba(30, 58, 138, 0.3);
    --lg-info-line: rgba(96, 165, 250, 0.35);
    --lg-info-ink: #93c5fd;

    --lg-canvas: #0b1220;
    --lg-surface: #111a2e;
    --lg-line: #22304a;
    --lg-field-line: #334561;
    --lg-field-hover: #4b6185;
    --lg-field-bg: #0d1627;
    --lg-disabled-bg: #17223a;
    --lg-ink: #e2e8f0;
    --lg-ink-2: #a8b6ca;
    --lg-ink-3: #8b9ab0;
    --lg-placeholder: #64748b;
    --lg-card-shadow:
      0 1px 2px rgba(0, 0, 0, 0.3), 0 12px 32px rgba(0, 0, 0, 0.35);

    --lg-brand-from: #070d1a;
    --lg-brand-to: #0f1d38;

    /* 深色模式下两栏底色接近，用分隔线明确边界 */
    .brand-panel {
      border-right: 1px solid var(--lg-line);
    }
  }

  /* ---------- 左侧品牌区 ---------- */
  .brand-panel {
    position: relative;
    display: flex;
    flex-direction: column;
    padding: 40px 56px;
    overflow: hidden;
    color: var(--lg-brand-ink);
    background: linear-gradient(
      160deg,
      var(--lg-brand-from) 0%,
      var(--lg-brand-to) 100%
    );
  }

  .brand-grid {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background-image:
      linear-gradient(rgba(148, 163, 184, 0.07) 1px, transparent 1px),
      linear-gradient(90deg, rgba(148, 163, 184, 0.07) 1px, transparent 1px);
    background-size: 40px 40px;
    mask-image: radial-gradient(ellipse at 30% 40%, #000 20%, transparent 75%);
  }

  .brand-head {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
  }

  .brand-logo {
    width: 36px;
    height: 36px;
    padding: 4px;
    object-fit: contain;
    border-radius: 8px;
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid var(--lg-brand-line);
  }

  .brand-name {
    font-size: 16px;
    font-weight: 600;
    letter-spacing: 0.02em;
  }

  .brand-body {
    position: relative;
    flex: 1;
    display: flex;
    flex-direction: column;
    justify-content: center;
    max-width: 520px;
    padding: 48px 0;
  }

  /* 品牌区唯一的视觉重点：一句说明系统用途的大标题 */
  .brand-title {
    margin: 0 0 32px;
    max-width: 12em;
    font-size: 40px;
    line-height: 1.25;
    font-weight: 600;
    letter-spacing: 0.01em;
    white-space: pre-line;
    text-wrap: balance;
  }

  .brand-points {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin: 0;
    padding: 20px 0 0;
    border-top: 1px solid var(--lg-brand-line);
    list-style: none;

    li {
      position: relative;
      padding-left: 18px;
      font-size: 15px;
      line-height: 1.5;
      color: var(--lg-brand-ink-2);

      &::before {
        content: '';
        position: absolute;
        left: 0;
        top: 0.6em;
        width: 6px;
        height: 6px;
        border-radius: 1px;
        background: #60a5fa;
      }
    }
  }

  /* ---------- 右侧认证区 ---------- */
  .auth-panel {
    position: relative;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .page-tools {
    display: flex;
    justify-content: flex-end;
    padding: 20px 32px 0;
    color: var(--lg-ink-2);

    :deep(.el-dropdown) {
      color: inherit;
    }

    :deep(.el-dropdown span:focus-visible) {
      outline: 2px solid var(--lg-primary);
      outline-offset: 2px;
    }
  }

  .auth-center {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 32px;
  }

  .auth-card {
    width: 100%;
    max-width: 420px;
    padding: 36px 32px 28px;
    border-radius: 12px;
    border: 1px solid var(--lg-line);
    background: var(--lg-surface);
    box-shadow: var(--lg-card-shadow);
    animation: cardIn 0.24s ease-out;
  }

  .card-header {
    margin-bottom: 24px;
  }

  .card-title {
    margin: 0 0 6px;
    font-size: 24px;
    line-height: 1.3;
    font-weight: 600;
    color: var(--lg-ink);
  }

  .card-subtitle {
    margin: 0;
    font-size: 14px;
    line-height: 1.5;
    color: var(--lg-ink-2);
  }

  /* ---------- 页面内反馈 ---------- */
  .form-notice {
    display: flex;
    gap: 10px;
    margin-bottom: 20px;
    padding: 10px 12px;
    border-radius: 8px;
    border: 1px solid;
    font-size: 14px;
    line-height: 1.5;

    &.is-error {
      color: var(--lg-danger-ink);
      background: var(--lg-danger-bg);
      border-color: var(--lg-danger-line);
    }

    &.is-warning {
      color: var(--lg-warning-ink);
      background: var(--lg-warning-bg);
      border-color: var(--lg-warning-line);
    }

    &.is-info {
      color: var(--lg-info-ink);
      background: var(--lg-info-bg);
      border-color: var(--lg-info-line);
    }

    .notice-icon {
      flex: 0 0 auto;
      margin-top: 3px;
      font-size: 16px;
    }

    .notice-title,
    .notice-detail {
      margin: 0;
    }

    .notice-detail {
      margin-top: 2px;
      font-size: 12px;
      opacity: 0.9;
    }
  }

  /* ---------- 表单 ---------- */
  .login-form {
    :deep(.el-form-item) {
      margin-bottom: 20px;
    }

    :deep(.el-form-item__label) {
      height: auto;
      margin-bottom: 6px;
      padding: 0;
      font-size: 14px;
      font-weight: 500;
      line-height: 1.4;
      color: var(--lg-ink);
    }

    :deep(.el-form-item__content) {
      line-height: 1.4;
    }

    :deep(.el-form-item__error) {
      position: static;
      padding-top: 6px;
      font-size: 12px;
      line-height: 1.4;
      color: var(--lg-danger);
    }

    :deep(.el-input) {
      --el-input-height: 44px;
      font-size: 15px;
    }

    :deep(.el-input__wrapper) {
      padding: 1px 12px;
      border-radius: 8px;
      background: var(--lg-field-bg);
      box-shadow: 0 0 0 1px var(--lg-field-line) inset;
      transition:
        box-shadow 0.16s ease,
        background-color 0.16s ease;
    }

    :deep(.el-input__wrapper:hover) {
      box-shadow: 0 0 0 1px var(--lg-field-hover) inset;
    }

    :deep(.el-input__wrapper.is-focus) {
      box-shadow:
        0 0 0 1px var(--lg-primary) inset,
        0 0 0 3px var(--lg-ring);
    }

    :deep(.el-form-item.is-error .el-input__wrapper) {
      box-shadow: 0 0 0 1px var(--lg-danger) inset;
    }

    :deep(.el-form-item.is-error .el-input__wrapper.is-focus) {
      box-shadow:
        0 0 0 1px var(--lg-danger) inset,
        0 0 0 3px var(--lg-danger-ring);
    }

    :deep(.el-input.is-disabled .el-input__wrapper) {
      background: var(--lg-disabled-bg);
      box-shadow: 0 0 0 1px var(--lg-line) inset;
      cursor: not-allowed;
    }

    :deep(.el-input__inner) {
      color: var(--lg-ink);

      &::placeholder {
        color: var(--lg-placeholder);
      }
    }

    :deep(.el-input.is-disabled .el-input__inner) {
      color: var(--lg-ink-3);
      -webkit-text-fill-color: var(--lg-ink-3);
    }

    :deep(.el-input__prefix),
    :deep(.el-input__suffix) {
      color: var(--lg-ink-3);
    }

    :deep(.el-input__password) {
      font-size: 16px;
    }
  }

  .field-hint {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 0 0;
    font-size: 12px;
    line-height: 1.4;
    color: var(--lg-ink-3);

    &.is-warning {
      color: var(--lg-warning-ink);
    }
  }

  .captcha-row {
    display: flex;
    gap: 8px;
    width: 100%;
  }

  .captcha-input {
    flex: 1 1 auto;
    min-width: 0;

    :deep(.el-input__inner) {
      font-variant-numeric: tabular-nums;
    }
  }

  .captcha-image {
    flex: 0 0 120px;
    height: 44px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 2px;
    overflow: hidden;
    border-radius: 8px;
    border: 1px solid var(--lg-field-line);
    /* 验证码图片为浅底深字：深色模式下同样保持白底以确保可读 */
    background: #ffffff;
    color: #475569;
    font-size: 12px;
    cursor: pointer;
    transition:
      border-color 0.16s ease,
      box-shadow 0.16s ease;

    img {
      width: 100%;
      height: 100%;
      object-fit: contain;
    }

    &:hover:not(:disabled) {
      border-color: var(--lg-primary);
    }

    &:focus-visible {
      outline: none;
      border-color: var(--lg-primary);
      box-shadow: 0 0 0 3px var(--lg-ring);
    }

    &:disabled {
      cursor: not-allowed;
      opacity: 0.6;
    }

    &.is-failed {
      color: #b91c1c;
    }
  }

  .captcha-meta {
    justify-content: space-between;
    width: 100%;
  }

  .text-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 0;
    border: none;
    border-radius: 4px;
    background: none;
    color: var(--lg-primary);
    font: inherit;
    font-size: 14px;
    line-height: 1.4;
    cursor: pointer;

    .captcha-meta & {
      font-size: 12px;
    }

    &:hover:not(:disabled) {
      color: var(--lg-primary-hover);
      text-decoration: underline;
      text-underline-offset: 3px;
    }

    &:focus-visible {
      outline: 2px solid var(--lg-primary);
      outline-offset: 2px;
    }

    &:disabled {
      color: var(--lg-ink-3);
      cursor: not-allowed;
    }

    &.is-muted {
      color: var(--lg-ink-3);
    }
  }

  .submit-btn {
    --el-button-bg-color: var(--lg-primary);
    --el-button-border-color: var(--lg-primary);
    --el-button-hover-bg-color: var(--lg-primary-hover);
    --el-button-hover-border-color: var(--lg-primary-hover);
    --el-button-active-bg-color: var(--lg-primary-active);
    --el-button-active-border-color: var(--lg-primary-active);
    --el-button-outline-color: var(--lg-ring);
    --el-button-disabled-bg-color: var(--lg-primary);
    --el-button-disabled-border-color: var(--lg-primary);
    --el-button-disabled-text-color: #ffffff;

    width: 100%;
    height: 44px;
    margin-top: 4px;
    border-radius: 8px;
    font-size: 15px;
    font-weight: 600;
    letter-spacing: 0.04em;

    &:focus-visible {
      outline: none;
      box-shadow: 0 0 0 3px var(--lg-ring);
    }

    &.is-loading {
      opacity: 0.8;
      cursor: progress;
    }
  }

  .aux-links {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    margin-top: 16px;
  }

  .page-footer {
    padding: 0 32px 24px;
    text-align: center;
    font-size: 12px;
    line-height: 1.6;
    color: var(--lg-ink-3);

    p {
      margin: 0;
    }
  }

  @keyframes cardIn {
    from {
      opacity: 0;
      transform: translateY(8px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .auth-card {
      animation: none;
    }

    .login-form :deep(.el-input__wrapper),
    .captcha-image {
      transition: none;
    }
  }

  @media (max-width: 1279px) {
    .login-page {
      grid-template-columns: 52% minmax(0, 1fr);
    }

    .brand-panel {
      padding: 36px 40px;
    }

    .brand-title {
      font-size: 34px;
    }
  }

  /* 窄屏：品牌区收为顶部紧凑栏，登录卡片单列居中 */
  @media (max-width: 1023px) {
    .login-page {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: auto 1fr;
    }

    .brand-panel {
      padding: 14px 20px;
    }

    .brand-grid,
    .brand-body {
      display: none;
    }

    .brand-logo {
      width: 32px;
      height: 32px;
    }

    .brand-name {
      font-size: 15px;
    }

    .page-tools {
      position: absolute;
      top: -60px;
      right: 12px;
      height: 60px;
      align-items: center;
      padding: 0;
      color: var(--lg-brand-ink-2);

      :deep(.el-dropdown span:hover) {
        background: rgba(255, 255, 255, 0.08);
      }
    }

    .auth-center {
      align-items: flex-start;
      padding: 32px 20px;
    }
  }

  @media (max-width: 480px) {
    .auth-center {
      padding: 20px 16px;
    }

    .auth-card {
      padding: 28px 20px 22px;
    }

    .card-title {
      font-size: 22px;
    }

    .captcha-image {
      flex-basis: 104px;
    }

    .page-footer {
      padding: 0 16px 20px;
    }
  }
</style>
