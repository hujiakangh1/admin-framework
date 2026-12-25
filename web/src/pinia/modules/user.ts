import { login, getUserInfo } from '@/api/user'
import { jsonInBlacklist } from '@/api/jwt'
import router from '@/router/index'
import axios from 'axios'
import { ElLoading } from 'element-plus'
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { useCookies } from '@vueuse/integrations/useCookies'
import { useStorage } from '@vueuse/core'
import { useRouterStore } from './router'
import { useAppStore } from '@/pinia'
import i18n from '@/i18n'
import type { ApiResponse } from '@/types/api'
import type {
  LoginOutcome,
  LoginPayload,
  LoginRejectedResult,
  LoginResult,
  UserInfo
} from '@/types/user'

const initialUserInfo: UserInfo = {
  uuid: '',
  nickName: '',
  headerImg: '',
  authority: {}
}

export const useUserStore = defineStore('user', () => {
  const appStore = useAppStore()
  const loadingInstance = ref<ReturnType<typeof ElLoading.service> | null>(null)
  const userInfo = ref<UserInfo>({ ...initialUserInfo })
  const token = useStorage('token', '')
  const xToken = useCookies()
  const currentToken = computed(() => token.value || xToken.get('x-token') || '')

  const setUserInfo = (value: UserInfo) => {
    userInfo.value = value
    if (value.originSetting) {
      const config = appStore.config as Record<string, unknown>
      Object.keys(config).forEach((key) => {
        if (value.originSetting?.[key] !== undefined) {
          config[key] = value.originSetting[key]
        }
      })
    }
  }

  const setToken = (value: string) => {
    token.value = value
    xToken.set('x-token', value)
  }

  const ClearStorage = async () => {
    token.value = ''
    xToken.remove('x-token')
    // 反向代理保留域名时，服务端写入的是带 Domain 的同名 Cookie，要单独清除。
    xToken.remove('x-token', { path: '/', domain: window.location.hostname })
    sessionStorage.clear()
    localStorage.removeItem('originSetting')
    localStorage.removeItem('token')
  }

  const NeedInit = async () => {
    await ClearStorage()
    await router.push({ name: 'Init', replace: true })
  }

  const ResetUserInfo = (value: Partial<UserInfo> = {}) => {
    userInfo.value = {
      ...userInfo.value,
      ...value
    }
  }

  const GetUserInfo = async () => {
    const response = await getUserInfo()
    if (response.code === 0) {
      setUserInfo(response.data.userInfo)
    }
    return response
  }

  const describeLoginError = (error: unknown): LoginOutcome => {
    if (axios.isAxiosError(error)) {
      if (error.code === 'ECONNABORTED' || error.code === 'ETIMEDOUT') {
        return { ok: false, reason: 'timeout' }
      }
      if (!error.response) {
        return { ok: false, reason: 'network' }
      }
      const data = error.response.data as Partial<ApiResponse> | undefined
      return { ok: false, reason: 'rejected', message: data?.msg }
    }
    return { ok: false, reason: 'unknown' }
  }

  // 菜单加载与首次跳转。登录页会展示失败原因，因此菜单接口不再弹全局提示。
  const enterConsole = async (): Promise<LoginOutcome> => {
    const routerStore = useRouterStore()
    await routerStore.SetAsyncRouter({ silentError: true })
    routerStore.asyncRouters.forEach((asyncRouter) => {
      router.addRoute(asyncRouter)
    })

    // /admin 只负责转到角色首页，所以同样要求首页可用。
    const redirect = router.currentRoute.value.query.redirect
    if (
      typeof redirect === 'string' &&
      !router.resolve(redirect).meta.adminEntry
    ) {
      await router.replace(redirect)
      return { ok: true }
    }

    const defaultRouter = userInfo.value.authority.defaultRouter
    if (!defaultRouter || !router.hasRoute(defaultRouter)) {
      return { ok: false, reason: 'no-home' }
    }
    await router.replace({ name: defaultRouter })

    const isWindows = /windows/i.test(navigator.userAgent)
    window.localStorage.setItem('osType', isWindows ? 'WIN' : 'MAC')

    return { ok: true }
  }

  const LoginIn = async (loginInfo: LoginPayload): Promise<LoginOutcome> => {
    let result: LoginResult
    try {
      const response = await login(loginInfo)
      if (response.code !== 0) {
        const { reason } = (response.data ?? {}) as LoginRejectedResult
        return {
          ok: false,
          reason: 'rejected',
          rejection: reason,
          message: response.msg
        }
      }
      result = response.data
    } catch (error) {
      console.error('LoginIn error:', error)
      return describeLoginError(error)
    }

    // 凭证校验阶段由登录按钮展示加载态；校验通过后再用遮罩覆盖路由加载与跳转。
    loadingInstance.value = ElLoading.service({
      fullscreen: true,
      text: i18n.global.t('login.signingIn')
    })
    let outcome: LoginOutcome
    try {
      setUserInfo(result.user)
      setToken(result.token)
      outcome = await enterConsole()
    } catch (error) {
      console.error('Enter console error:', error)
      outcome = { ok: false, reason: 'entry' }
    } finally {
      loadingInstance.value?.close()
    }

    // 留着 token 会让 /login 一直跳去 404，用户无法重试或更换账号。
    if (!outcome.ok) {
      await ClearStorage()
      userInfo.value = { ...initialUserInfo }
    }
    return outcome
  }

  const LoginOut = async () => {
    const response = (await jsonInBlacklist()) as unknown as ApiResponse
    if (response.code !== 0) {
      return
    }

    await ClearStorage()
    router.push({ name: 'Login', replace: true })
    window.location.reload()
  }

  return {
    userInfo,
    token: currentToken,
    NeedInit,
    ResetUserInfo,
    GetUserInfo,
    LoginIn,
    LoginOut,
    setToken,
    loadingInstance,
    ClearStorage
  }
})
