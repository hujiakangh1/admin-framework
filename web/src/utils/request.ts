import axios, { type AxiosError, type AxiosRequestConfig } from 'axios'
import { useUserStore } from '@/pinia/modules/user'
import { ElLoading, ElMessage } from 'element-plus'
import { emitter } from '@/utils/bus'
import router from '@/router/index'
import type { ApiResponse } from '@/types/api'

const DEFAULT_REQUEST_TIMEOUT = 1000 * 60 * 10
const DEFAULT_LOADING_FORCE_CLOSE_DELAY = 30000

const service = axios.create()

let activeAxios = 0
let persistentLoadingCount = 0
let timer: ReturnType<typeof setTimeout> | null = null
let forceCloseTimer: ReturnType<typeof setTimeout> | null = null
let loadingInstance: ReturnType<typeof ElLoading.service> | null = null
let isLoadingVisible = false

const clearLoadingTimers = () => {
  if (timer) {
    clearTimeout(timer)
    timer = null
  }

  if (forceCloseTimer) {
    clearTimeout(forceCloseTimer)
    forceCloseTimer = null
  }
}

const closeLoadingInstance = () => {
  if (isLoadingVisible && loadingInstance) {
    loadingInstance.close()
  }
  loadingInstance = null
  isLoadingVisible = false
}

const scheduleForceClose = () => {
  if (!isLoadingVisible || activeAxios <= 0 || persistentLoadingCount > 0) {
    return
  }

  forceCloseTimer = setTimeout(() => {
    if (isLoadingVisible && loadingInstance) {
      console.warn(
        `Loading force closed after ${DEFAULT_LOADING_FORCE_CLOSE_DELAY}ms`
      )
      closeLoadingInstance()
      activeAxios = 0
      persistentLoadingCount = 0
    }
  }, DEFAULT_LOADING_FORCE_CLOSE_DELAY)
}

const showLoading = (option: AxiosRequestConfig['loadingOption'] = {}) => {
  const loadDom = document.getElementById('gva-base-load-dom')
  const loadingOption = {
    target: null as HTMLElement | string | null,
    ...option
  } as Record<string, unknown> & {
    target: HTMLElement | string | null
    persistLoading?: boolean
  }
  const persistLoading = Boolean(loadingOption.persistLoading)

  delete loadingOption.persistLoading

  activeAxios++
  if (persistLoading) {
    persistentLoadingCount++
  }

  clearLoadingTimers()

  timer = setTimeout(() => {
    if (activeAxios > 0 && !isLoadingVisible) {
      if (!loadingOption.target) {
        loadingOption.target = loadDom
      }
      loadingInstance = ElLoading.service(
        loadingOption as unknown as Parameters<typeof ElLoading.service>[0]
      )
      isLoadingVisible = true
    }

    scheduleForceClose()
  }, 400)
}

const closeLoading = (option: AxiosRequestConfig['loadingOption'] = {}) => {
  activeAxios--
  if (option.persistLoading && persistentLoadingCount > 0) {
    persistentLoadingCount--
  }

  if (activeAxios <= 0) {
    activeAxios = 0
    persistentLoadingCount = 0
    clearLoadingTimers()
    closeLoadingInstance()
    return
  }

  if (forceCloseTimer) {
    clearTimeout(forceCloseTimer)
    forceCloseTimer = null
  }

  scheduleForceClose()
}

export const resetLoading = () => {
  activeAxios = 0
  persistentLoadingCount = 0
  clearLoadingTimers()
  closeLoadingInstance()
}

service.interceptors.request.use(
  (config) => {
    if (typeof config.timeout === 'undefined') {
      config.timeout = DEFAULT_REQUEST_TIMEOUT
    }

    if (!config.donNotShowLoading && !config.publicRequest) {
      showLoading(config.loadingOption)
    }

    config.baseURL = config.baseURL || import.meta.env.VITE_BASE_API

    if (config.publicRequest) {
      config.withCredentials = false
      return config
    }

    const userStore = useUserStore()
    const userInfo = userStore.userInfo as { ID?: string | number }
    config.headers.set('Content-Type', 'application/json')
    config.headers.set('x-token', userStore.token)
    config.headers.set('x-user-id', userInfo.ID)

    return config
  },
  (error) => {
    if (!error.config?.donNotShowLoading) {
      closeLoading(error.config?.loadingOption)
    }

    emitter.emit('show-error', {
      code: 'request',
      message: error.message || 'Request failed'
    })

    return error
  }
)

const getErrorMessage = (error: AxiosError<ApiResponse<unknown>>) =>
  error.response?.data?.msg || error.response?.statusText || 'Request failed'

service.interceptors.response.use(
  (response) => {
    if (response.config.publicRequest) {
      return response.data
    }
    const userStore = useUserStore()

    if (!response.config.donNotShowLoading) {
      closeLoading(response.config.loadingOption)
    }

    if (response.headers['new-token']) {
      userStore.setToken(response.headers['new-token'])
    }

    if (typeof response.data.code === 'undefined') {
      return response
    }

    if (response.data.code === 0 || response.headers.success === 'true') {
      if (response.headers.msg) {
        response.data.msg = decodeURI(response.headers.msg)
      }
      return response.data
    }

    if (!response.config.silentError) {
      ElMessage({
        showClose: true,
        message: response.data.msg || decodeURI(response.headers.msg),
        type: 'error'
      })
    }

    return response.data.msg ? response.data : response
  },
  (error: AxiosError<ApiResponse<unknown>>) => {
    if (error.config?.publicRequest) {
      return Promise.reject(error)
    }
    if (!error.config?.donNotShowLoading) {
      closeLoading(error.config?.loadingOption)
    }

    if (!error.response) {
      resetLoading()
    }

    if (error.config?.silentError) {
      return Promise.reject(error)
    }

    if (!error.response) {
      emitter.emit('show-error', {
        code: 'network',
        message: getErrorMessage(error)
      })
      return Promise.reject(error)
    }

    if (error.response.status === 401) {
      emitter.emit('show-error', {
        code: '401',
        message: getErrorMessage(error),
        fn: () => {
          const userStore = useUserStore()
          userStore.ClearStorage()
          router.push({ name: 'Login', replace: true })
        }
      })
      return Promise.reject(error)
    }

    emitter.emit('show-error', {
      code: error.response.status,
      message: getErrorMessage(error)
    })
    return Promise.reject(error)
  }
)

if (typeof window !== 'undefined') {
  window.addEventListener('pagehide', resetLoading)
}

export const request = <T>(config: AxiosRequestConfig): Promise<T> =>
  service.request(config) as Promise<T>

export default service
