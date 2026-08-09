<template>
  <div class="login-container">
    <div class="ambient-layer ambient-layer-one"></div>
    <div class="ambient-layer ambient-layer-two"></div>
    <div class="grid-overlay"></div>

    <div class="particles-wrapper">
      <Particles
        :particle-count="72"
        :particle-size="2.4"
        :line-distance="136"
        :line-opacity="0.14"
        particle-color="rgba(24, 144, 255, 0.72)"
        line-color="rgba(24, 144, 255, 0.18)"
      />
    </div>

    <div class="login-left">
      <div class="brand-content">
        <span class="brand-badge">Enterprise Console</span>
        <div class="brand-logo">
          <img src="@/assets/runtolog.png" alt="logo" class="logo-img" />
          <div class="logo-glow"></div>
        </div>
        <div class="brand-copy">
          <h1 class="brand-slogan">{{ t('login.systemTitle') }}</h1>
          <p class="brand-subtitle">{{ t('login.systemSubtitle') }}</p>
        </div>
        <div class="brand-highlights">
          <div class="highlight-item">
            <span class="highlight-dot"></span>
            <div>
              <strong>统一业务入口</strong>
              <p>聚合组织、流程与协同能力，保持后台体验一致且高效。</p>
            </div>
          </div>
          <div class="highlight-item">
            <span class="highlight-dot"></span>
            <div>
              <strong>实时数据反馈</strong>
              <p>关键状态与审批进展一屏掌握，减少切换与等待成本。</p>
            </div>
          </div>
          <div class="highlight-item">
            <span class="highlight-dot"></span>
            <div>
              <strong>细粒度权限控制</strong>
              <p>通过统一鉴权与菜单能力，保障多角色场景下的安全访问。</p>
            </div>
          </div>
        </div>
        <div class="brand-decoration">
          <div class="decoration-line"></div>
          <div class="decoration-dots">
            <span></span><span></span><span></span>
          </div>
        </div>
      </div>
    </div>

    <div class="login-right">
      <div class="login-card" :class="{ 'is-loading': loading }">
        <div class="card-shell"></div>
        <div class="card-content">
          <div class="card-header">
            <span class="card-kicker">Secure Sign In</span>
            <h2 class="card-title">{{ t('login.title') }}</h2>
            <p class="card-subtitle">{{ t('login.welcome') }}</p>
          </div>

          <el-form
            ref="loginForm"
            :model="loginFormData"
            :rules="rules"
            :validate-on-rule-change="false"
            @keyup.enter="submitForm"
            class="login-form"
          >
            <el-form-item prop="username" class="form-item-custom">
              <div class="field-shell">
                <span class="field-label">账号</span>
                <el-input
                  v-model="loginFormData.username"
                  size="large"
                  :placeholder="t('login.usernamePlaceholder')"
                  prefix-icon="User"
                />
              </div>
            </el-form-item>

            <el-form-item prop="password" class="form-item-custom">
              <div class="field-shell">
                <span class="field-label">密码</span>
                <el-input
                  v-model="loginFormData.password"
                  show-password
                  size="large"
                  type="password"
                  :placeholder="t('login.passwordPlaceholder')"
                  prefix-icon="Lock"
                />
              </div>
            </el-form-item>

            <el-form-item
              v-if="loginFormData.openCaptcha"
              prop="captcha"
              class="form-item-custom"
            >
              <div class="field-shell field-shell-captcha">
                <div class="captcha-head">
                  <span class="field-label">验证码</span>
                  <button class="captcha-refresh" type="button" @click="loginVerify()">
                    刷新
                  </button>
                </div>
                <div class="captcha-row">
                  <el-input
                    v-model="loginFormData.captcha"
                    :placeholder="t('login.captchaPlaceholder')"
                    size="large"
                    prefix-icon="CircleCheck"
                    class="captcha-input"
                  />
                  <div class="captcha-wrapper" @click="loginVerify()">
                    <img
                      v-if="picPath"
                      :src="picPath"
                      :alt="t('login.captchaPlaceholder')"
                      class="captcha-img"
                    />
                  </div>
                </div>
              </div>
            </el-form-item>

            <div class="submit-meta">
              <span>安全登录 · 企业级访问控制</span>
              <span v-if="loginFormData.openCaptcha">验证码区分大小写请以图片为准</span>
            </div>

            <el-form-item class="form-item-btn">
              <el-button
                type="primary"
                size="large"
                class="login-btn"
                :loading="loading"
                @click="submitForm"
              >
                {{ t('login.loginBtn') }}
              </el-button>
            </el-form-item>

            <el-form-item v-if="isDev" class="form-item-btn form-item-secondary-btn">
              <el-button
                type="info"
                size="large"
                class="init-btn"
                @click="checkInit"
              >
                {{ t('login.goInit') }}
              </el-button>
            </el-form-item>
          </el-form>

          <div class="card-footer">
            <span class="footer-tip">切换语言 / Language</span>
            <LangSwitcher />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { captcha } from '@/api/user'
  import { checkDB } from '@/api/initdb'
  import { reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import type { FormInstance, FormRules } from 'element-plus'
  import { useRouter } from 'vue-router'
  import { useUserStore } from '@/pinia/modules/user'
  import { isDev } from '@/utils/env.js'
  import { useI18n } from 'vue-i18n'
  import LangSwitcher from '@/components/LangSwitcher.vue'
  import Particles from '@/components/Particles.vue'

  const { t } = useI18n()
  const loading = ref(false)

  defineOptions({
    name: 'Login'
  })

  const router = useRouter()
  const captchaRequiredLength = ref(6)

  interface LoginFormData {
    username: string
    password: string
    captcha: string
    captchaId: string
    openCaptcha: boolean
  }

  type FormValidator = (
    _rule: unknown,
    _value: string,
    _callback: (_error?: Error) => void
  ) => void

  const checkUsername: FormValidator = (_rule, value, callback) => {
    if (value.length < 5) {
      return callback(new Error(t('login.invalidUsername')))
    }
    callback()
  }

  const checkPassword: FormValidator = (_rule, value, callback) => {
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
      return callback(new Error(t('login.invalidCaptcha')))
    }
    if (!/^\d+$/.test(sanitizedValue)) {
      return callback(new Error(t('login.captchaMustBeNumber')))
    }
    if (sanitizedValue.length < captchaRequiredLength.value) {
      return callback(
        new Error(t('login.captchaLengthError', { length: captchaRequiredLength.value }))
      )
    }
    if (sanitizedValue !== value) {
      loginFormData.captcha = sanitizedValue
    }
    callback()
  }

  const loginVerify = async () => {
    const ele = await captcha()
    captchaRequiredLength.value = Number(ele.data?.captchaLength) || 0
    picPath.value = ele.data?.picPath
    loginFormData.captchaId = ele.data?.captchaId
    loginFormData.openCaptcha = ele.data?.openCaptcha
  }
  loginVerify()

  const loginForm = ref<FormInstance>()
  const picPath = ref('')
  const loginFormData = reactive<LoginFormData>({
    username: 'admin',
    password: '',
    captcha: '',
    captchaId: '',
    openCaptcha: false
  })
  const rules: FormRules<LoginFormData> = {
    username: [{ validator: checkUsername, trigger: 'blur' }],
    password: [{ validator: checkPassword, trigger: 'blur' }],
    captcha: [{ validator: checkCaptcha, trigger: 'blur' }]
  }

  const userStore = useUserStore()
  const login = async () => {
    loading.value = true
    try {
      return await userStore.LoginIn(loginFormData)
    } finally {
      loading.value = false
    }
  }

  const submitForm = async () => {
    const valid = await loginForm.value?.validate().catch(() => false)
    if (!valid) {
      ElMessage({
        type: 'error',
        message: t('login.fillForm'),
        showClose: true
      })
      return false
    }

    const flag = await login()
    if (!flag) {
      await loginVerify()
      return false
    }

    return true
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
</script>

<style lang="scss" scoped>
.login-container {
  --brand-primary: #1890ff;
  --brand-primary-deep: #0f6fd6;
  --brand-primary-soft: rgba(24, 144, 255, 0.16);
  --brand-border: rgba(147, 197, 253, 0.18);
  --surface-primary: rgba(9, 17, 34, 0.74);
  --surface-secondary: rgba(255, 255, 255, 0.06);
  --surface-hover: rgba(255, 255, 255, 0.1);
  --text-primary: rgba(255, 255, 255, 0.96);
  --text-secondary: rgba(226, 232, 240, 0.76);
  --text-muted: rgba(191, 219, 254, 0.62);
  display: flex;
  width: 100%;
  min-height: 100vh;
  position: relative;
  overflow-x: hidden;
  overflow-y: auto;
  background:
    radial-gradient(circle at 14% 20%, rgba(24, 144, 255, 0.18), transparent 30%),
    radial-gradient(circle at 84% 18%, rgba(56, 189, 248, 0.12), transparent 26%),
    linear-gradient(135deg, #06101f 0%, #0b1728 42%, #0f1d31 100%);
}

.ambient-layer {
  position: absolute;
  inset: auto;
  border-radius: 999px;
  pointer-events: none;
  filter: blur(12px);
  z-index: 0;
}

.ambient-layer-one {
  top: 12%;
  left: 8%;
  width: 420px;
  height: 420px;
  background: radial-gradient(circle, rgba(24, 144, 255, 0.22) 0%, rgba(24, 144, 255, 0) 70%);
  animation: ambientFloat 12s ease-in-out infinite;
}

.ambient-layer-two {
  right: -140px;
  bottom: -120px;
  width: 460px;
  height: 460px;
  background: radial-gradient(circle, rgba(59, 130, 246, 0.18) 0%, rgba(59, 130, 246, 0) 72%);
  animation: ambientFloat 14s ease-in-out infinite reverse;
}

.grid-overlay {
  position: absolute;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background-image:
    linear-gradient(rgba(148, 163, 184, 0.05) 1px, transparent 1px),
    linear-gradient(90deg, rgba(148, 163, 184, 0.05) 1px, transparent 1px);
  background-size: 48px 48px;
  mask-image: linear-gradient(135deg, rgba(0, 0, 0, 0.7), transparent 88%);
}

.particles-wrapper {
  position: fixed;
  inset: 0;
  z-index: 0;
  pointer-events: none;
}

.login-left,
.login-right {
  position: relative;
  z-index: 1;
  padding: 48px;
}

.login-left {
  width: 58%;
  display: flex;
  align-items: center;
  justify-content: center;

  &::before {
    content: '';
    position: absolute;
    inset: 10% auto 10% 8%;
    width: min(52vw, 660px);
    border-radius: 32px;
    border: 1px solid rgba(148, 163, 184, 0.08);
    background: linear-gradient(180deg, rgba(255, 255, 255, 0.04), rgba(255, 255, 255, 0));
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.04);
    transform: rotate(-6deg);
  }
}

.brand-content {
  position: relative;
  z-index: 2;
  max-width: 620px;
  color: var(--text-primary);
  animation: fadeUpIn 0.7s ease-out;
}

.brand-badge {
  display: inline-flex;
  align-items: center;
  margin-bottom: 26px;
  padding: 8px 14px;
  border-radius: 999px;
  border: 1px solid rgba(125, 211, 252, 0.2);
  background: rgba(8, 47, 73, 0.38);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.08);
  color: rgba(224, 242, 254, 0.88);
  font-size: 12px;
  letter-spacing: 0.18em;
  text-transform: uppercase;
}

.brand-logo {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 30px;

  .logo-img {
    width: 124px;
    height: 124px;
    padding: 12px;
    object-fit: contain;
    border-radius: 30px;
    background: rgba(255, 255, 255, 0.08);
    border: 1px solid rgba(219, 234, 254, 0.18);
    backdrop-filter: blur(20px);
    box-shadow:
      0 24px 60px rgba(8, 15, 31, 0.45),
      inset 0 1px 0 rgba(255, 255, 255, 0.1);
    position: relative;
    z-index: 2;
  }

  .logo-glow {
    position: absolute;
    width: 180px;
    height: 180px;
    border-radius: 50%;
    background: radial-gradient(circle, rgba(24, 144, 255, 0.34) 0%, rgba(24, 144, 255, 0) 72%);
    animation: glowPulse 4.6s ease-in-out infinite;
  }
}

.brand-copy {
  margin-bottom: 34px;
}

.brand-slogan {
  margin: 0 0 14px;
  font-size: clamp(32px, 4.2vw, 52px);
  line-height: 1.12;
  font-weight: 700;
  letter-spacing: 0.02em;
  text-shadow: 0 10px 32px rgba(15, 23, 42, 0.4);
}

.brand-subtitle {
  margin: 0;
  max-width: 560px;
  font-size: 16px;
  line-height: 1.8;
  color: var(--text-secondary);
}

.brand-highlights {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
}

.highlight-item {
  padding: 18px 18px 20px;
  border-radius: 20px;
  border: 1px solid rgba(148, 163, 184, 0.12);
  background: rgba(255, 255, 255, 0.05);
  backdrop-filter: blur(14px);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.06);
  transition: transform 0.3s ease, border-color 0.3s ease, background 0.3s ease;

  &:hover {
    transform: translateY(-2px);
    border-color: rgba(24, 144, 255, 0.28);
    background: rgba(255, 255, 255, 0.07);
  }

  strong {
    display: block;
    margin-bottom: 8px;
    font-size: 15px;
    color: var(--text-primary);
  }

  p {
    margin: 0;
    color: var(--text-muted);
    font-size: 13px;
    line-height: 1.75;
  }
}

.highlight-dot {
  display: inline-flex;
  width: 10px;
  height: 10px;
  margin-bottom: 16px;
  border-radius: 999px;
  background: linear-gradient(135deg, rgba(125, 211, 252, 1), rgba(24, 144, 255, 1));
  box-shadow: 0 0 0 6px rgba(24, 144, 255, 0.12);
}

.brand-decoration {
  margin-top: 36px;
  display: flex;
  align-items: center;
  gap: 18px;
}

.decoration-line {
  width: 112px;
  height: 1px;
  background: linear-gradient(90deg, rgba(24, 144, 255, 0), rgba(24, 144, 255, 0.82), rgba(24, 144, 255, 0));
}

.decoration-dots {
  display: flex;
  gap: 10px;

  span {
    width: 8px;
    height: 8px;
    border-radius: 999px;
    background: rgba(125, 211, 252, 0.78);

    &:nth-child(2) {
      animation: blink 1.8s infinite 0.25s;
    }

    &:nth-child(3) {
      animation: blink 1.8s infinite 0.5s;
    }
  }
}

.login-right {
  width: 42%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.login-card {
  position: relative;
  width: 100%;
  max-width: 470px;
  border-radius: 30px;
  border: 1px solid var(--brand-border);
  background: linear-gradient(180deg, rgba(8, 18, 35, 0.88), rgba(8, 17, 32, 0.72));
  backdrop-filter: blur(24px);
  box-shadow:
    0 28px 70px rgba(2, 8, 23, 0.48),
    inset 0 1px 0 rgba(255, 255, 255, 0.08);
  overflow: hidden;
  animation: softScaleIn 0.72s ease-out;

  &.is-loading {
    box-shadow:
      0 32px 76px rgba(2, 8, 23, 0.56),
      0 0 0 1px rgba(24, 144, 255, 0.18),
      inset 0 1px 0 rgba(255, 255, 255, 0.08);
  }
}

.card-shell {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background:
    linear-gradient(160deg, rgba(255, 255, 255, 0.1), transparent 30%),
    radial-gradient(circle at top right, rgba(24, 144, 255, 0.16), transparent 26%);
}

.card-content {
  position: relative;
  z-index: 1;
  padding: 42px 40px 34px;
}

.card-header {
  margin-bottom: 30px;
}

.card-kicker {
  display: inline-flex;
  margin-bottom: 14px;
  color: rgba(125, 211, 252, 0.88);
  font-size: 12px;
  letter-spacing: 0.18em;
  text-transform: uppercase;
}

.card-title {
  margin: 0 0 10px;
  font-size: 32px;
  line-height: 1.18;
  font-weight: 700;
  color: var(--text-primary);
}

.card-subtitle {
  margin: 0;
  color: var(--text-secondary);
  font-size: 14px;
  line-height: 1.75;
}

.login-form {
  .form-item-custom {
    margin-bottom: 22px;
  }

  :deep(.el-form-item__content) {
    display: block;
  }

  :deep(.el-input) {
    --el-input-hover-border-color: rgba(24, 144, 255, 0.48);
    --el-input-focus-border-color: rgba(24, 144, 255, 0.82);
  }

  :deep(.el-input__wrapper) {
    min-height: 56px;
    border-radius: 18px;
    background: rgba(255, 255, 255, 0.05);
    box-shadow:
      inset 0 0 0 1px rgba(148, 163, 184, 0.14),
      0 0 0 0 rgba(24, 144, 255, 0);
    transition: box-shadow 0.28s ease, background 0.28s ease, transform 0.28s ease;

    &:hover {
      background: rgba(255, 255, 255, 0.075);
      box-shadow:
        inset 0 0 0 1px rgba(24, 144, 255, 0.34),
        0 0 0 0 rgba(24, 144, 255, 0);
    }

    &.is-focus {
      background: rgba(255, 255, 255, 0.08);
      box-shadow:
        inset 0 0 0 1px rgba(24, 144, 255, 0.7),
        0 0 0 4px rgba(24, 144, 255, 0.14);
      transform: translateY(-1px);
    }
  }

  :deep(.el-input__inner) {
    color: var(--text-primary);
    font-size: 15px;

    &::placeholder {
      color: rgba(191, 219, 254, 0.38);
    }
  }

  :deep(.el-input__prefix-inner) {
    color: rgba(125, 211, 252, 0.84);
  }

  :deep(.el-input__suffix-inner) {
    color: rgba(226, 232, 240, 0.78);
  }

  :deep(.el-form-item__error) {
    padding-top: 8px;
    color: #fca5a5;
  }
}

.field-shell {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.field-label {
  font-size: 13px;
  font-weight: 600;
  color: rgba(226, 232, 240, 0.88);
  letter-spacing: 0.04em;
}

.field-shell-captcha {
  gap: 12px;
}

.captcha-row {
  display: flex;
  align-items: stretch;
  gap: 12px;
  width: 100%;
}

.captcha-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.captcha-refresh {
  padding: 0;
  border: none;
  background: transparent;
  color: rgba(125, 211, 252, 0.88);
  font-size: 12px;
  cursor: pointer;
  transition: color 0.25s ease, transform 0.25s ease;

  &:hover {
    color: var(--text-primary);
    transform: translateY(-1px);
  }
}

.captcha-input {
  flex: 1 1 auto;
  min-width: 0;

  :deep(.el-input__wrapper) {
    min-height: 56px;
  }
}

.captcha-wrapper {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 136px;
  min-width: 136px;
  min-height: 56px;
  padding: 6px 10px;
  border-radius: 14px;
  cursor: pointer;
  overflow: hidden;
  border: 1px solid rgba(24, 144, 255, 0.32);
  background: linear-gradient(135deg, #ffffff 0%, #eef7ff 100%);
  box-shadow: 0 8px 22px rgba(24, 144, 255, 0.14), inset 0 1px 0 rgba(255, 255, 255, 0.9);
  transition: transform 0.25s ease, border-color 0.25s ease, box-shadow 0.25s ease;

  &:hover {
    transform: translateY(-1px);
    border-color: rgba(24, 144, 255, 0.58);
    box-shadow: 0 10px 24px rgba(24, 144, 255, 0.2), inset 0 1px 0 rgba(255, 255, 255, 0.95);
  }

  .captcha-img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }
}

.submit-meta {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin: 8px 0 22px;
  color: rgba(191, 219, 254, 0.58);
  font-size: 12px;
  line-height: 1.6;
}

.form-item-btn {
  margin-bottom: 16px;

  :deep(.el-form-item__content) {
    display: block;
  }

  .login-btn,
  .init-btn {
    width: 100%;
    height: 54px;
    border-radius: 18px;
    font-size: 16px;
    font-weight: 600;
    transition: transform 0.28s ease, box-shadow 0.28s ease, background 0.28s ease, border-color 0.28s ease;
  }

  .login-btn {
    border: none;
    background: linear-gradient(135deg, #1890ff 0%, #0f6fd6 100%);
    box-shadow: 0 16px 32px rgba(24, 144, 255, 0.3);

    &:hover {
      transform: translateY(-2px);
      box-shadow: 0 20px 38px rgba(24, 144, 255, 0.36);
      background: linear-gradient(135deg, #34a0ff 0%, #1577df 100%);
    }

    &:active {
      transform: translateY(-1px);
    }
  }

  .init-btn {
    color: var(--text-primary);
    border: 1px solid rgba(148, 163, 184, 0.18);
    background: rgba(255, 255, 255, 0.05);
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.06);

    &:hover {
      transform: translateY(-1px);
      border-color: rgba(24, 144, 255, 0.36);
      background: rgba(255, 255, 255, 0.08);
    }
  }
}

.form-item-secondary-btn {
  margin-bottom: 0;
}

.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-top: 28px;
  padding-top: 22px;
  border-top: 1px solid rgba(148, 163, 184, 0.12);
}

.footer-tip {
  color: rgba(191, 219, 254, 0.62);
  font-size: 12px;
}

@keyframes ambientFloat {
  0%,
  100% {
    transform: translate3d(0, 0, 0) scale(1);
  }
  50% {
    transform: translate3d(12px, -18px, 0) scale(1.04);
  }
}

@keyframes glowPulse {
  0%,
  100% {
    transform: scale(1);
    opacity: 0.52;
  }
  50% {
    transform: scale(1.16);
    opacity: 0.76;
  }
}

@keyframes blink {
  0%,
  100% {
    opacity: 0.45;
    transform: scale(1);
  }
  50% {
    opacity: 1;
    transform: scale(1.22);
  }
}

@keyframes fadeUpIn {
  from {
    opacity: 0;
    transform: translateY(18px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes softScaleIn {
  from {
    opacity: 0;
    transform: translateY(18px) scale(0.985);
  }
  to {
    opacity: 1;
    transform: translateY(0) scale(1);
  }
}

@media (max-width: 1280px) {
  .login-left,
  .login-right {
    padding: 36px;
  }

  .brand-highlights {
    grid-template-columns: 1fr;
  }

  .brand-slogan {
    font-size: clamp(30px, 4vw, 42px);
  }

  .login-card {
    max-width: 440px;
  }
}

@media (max-width: 960px) {
  .login-container {
    flex-direction: column;
  }

  .login-left,
  .login-right {
    width: 100%;
    padding: 24px;
  }

  .login-left {
    min-height: 320px;
    align-items: flex-end;

    &::before {
      inset: 12% 10% auto 10%;
      width: auto;
      height: 70%;
      transform: rotate(-4deg);
    }
  }

  .brand-content {
    max-width: 100%;
  }

  .brand-highlights {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 14px;
  }

  .login-right {
    align-items: flex-start;
    padding-top: 8px;
  }

  .login-card {
    max-width: 100%;
  }
}

@media (max-width: 768px) {
  .login-left {
    min-height: auto;
    padding-bottom: 12px;

    &::before {
      display: none;
    }
  }

  .brand-badge {
    margin-bottom: 18px;
  }

  .brand-logo {
    margin-bottom: 22px;

    .logo-img {
      width: 94px;
      height: 94px;
      border-radius: 24px;
    }

    .logo-glow {
      width: 140px;
      height: 140px;
    }
  }

  .brand-slogan {
    font-size: 28px;
  }

  .brand-subtitle {
    font-size: 14px;
    line-height: 1.7;
  }

  .brand-highlights {
    grid-template-columns: 1fr;
  }

  .brand-decoration {
    margin-top: 24px;
  }

  .login-card {
    border-radius: 24px;
  }

  .card-content {
    padding: 32px 22px 24px;
  }

  .card-title {
    font-size: 28px;
  }

  .submit-meta,
  .card-footer {
    flex-direction: column;
    align-items: flex-start;
  }
}

@media (max-width: 480px) {
  .login-left,
  .login-right {
    padding: 18px;
  }

  .brand-badge {
    padding: 7px 12px;
    font-size: 11px;
  }

  .brand-copy {
    margin-bottom: 22px;
  }

  .brand-slogan {
    font-size: 24px;
  }

  .highlight-item {
    padding: 16px;
  }

  .card-content {
    padding: 28px 18px 20px;
  }

  .card-title {
    font-size: 26px;
  }

  .captcha-input :deep(.el-input__wrapper) {
    padding-right: 98px;
  }

  .captcha-wrapper {
    width: 84px;
    height: 40px;
    margin-right: 6px;
  }
}
</style>
