import { login, getUserInfo } from '@/api/user'
import { jsonInBlacklist } from '@/api/jwt'
import router from '@/router/index'
import axios from 'axios'
import { ElLoading, ElMessage } from 'element-plus'
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { useCookies } from '@vueuse/integrations/useCookies'
import { useStorage } from '@vueuse/core'
import { useRouterStore } from './router'
import { useAppStore } from '@/pinia'
import type { ApiResponse } from '@/types/api'
import type { LoginOutcome, LoginPayload, UserInfo } from '@/types/user'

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

  const LoginIn = async (loginInfo: LoginPayload): Promise<LoginOutcome> => {
    try {
      const response = await login(loginInfo)
      if (response.code !== 0) {
        return { ok: false, reason: 'rejected', message: response.msg }
      }

      // 凭证校验阶段由登录按钮展示加载态；校验通过后再用遮罩覆盖路由加载与跳转。
      loadingInstance.value = ElLoading.service({
        fullscreen: true,
        text: 'Login in progress...'
      })

      setUserInfo(response.data.user)
      setToken(response.data.token)

      const routerStore = useRouterStore()
      await routerStore.SetAsyncRouter()
      routerStore.asyncRouters.forEach((asyncRouter) => {
        router.addRoute(asyncRouter)
      })

      const redirect = router.currentRoute.value.query.redirect
      if (typeof redirect === 'string') {
        await router.replace(redirect)
        return { ok: true }
      }

      const defaultRouter = userInfo.value.authority.defaultRouter
      if (!defaultRouter || !router.hasRoute(defaultRouter)) {
        ElMessage.error('不存在可登录的首页，请联系管理员配置')
      } else {
        await router.replace({ name: defaultRouter })
      }

      const isWindows = /windows/i.test(navigator.userAgent)
      window.localStorage.setItem('osType', isWindows ? 'WIN' : 'MAC')

      return { ok: true }
    } catch (error) {
      console.error('LoginIn error:', error)
      return describeLoginError(error)
    } finally {
      loadingInstance.value?.close()
    }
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
