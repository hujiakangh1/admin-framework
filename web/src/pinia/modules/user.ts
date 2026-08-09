import { login, getUserInfo } from '@/api/user'
import { jsonInBlacklist } from '@/api/jwt'
import router from '@/router/index'
import { ElLoading, ElMessage } from 'element-plus'
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { useCookies } from '@vueuse/integrations/useCookies'
import { useStorage } from '@vueuse/core'
import { useRouterStore } from './router'
import { useAppStore } from '@/pinia'
import type { ApiResponse } from '@/types/api'
import type { LoginPayload, UserInfo } from '@/types/user'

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

  const LoginIn = async (loginInfo: LoginPayload): Promise<boolean> => {
    try {
      loadingInstance.value = ElLoading.service({
        fullscreen: true,
        text: 'Login in progress...'
      })

      const response = await login(loginInfo)
      if (response.code !== 0) {
        return false
      }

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
        return true
      }

      const defaultRouter = userInfo.value.authority.defaultRouter
      if (!defaultRouter || !router.hasRoute(defaultRouter)) {
        ElMessage.error('不存在可登录的首页，请联系管理员配置')
      } else {
        await router.replace({ name: defaultRouter })
      }

      const isWindows = /windows/i.test(navigator.userAgent)
      window.localStorage.setItem('osType', isWindows ? 'WIN' : 'MAC')

      return true
    } catch (error) {
      console.error('LoginIn error:', error)
      return false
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
