import 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    donNotShowLoading?: boolean
    loadingOption?: Record<string, unknown> & {
      persistLoading?: boolean
    }
  }
}
