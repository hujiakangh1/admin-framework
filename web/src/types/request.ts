import 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** Anonymous portal transport: no credentials, loading overlay or admin errors. */
    publicRequest?: boolean
    donNotShowLoading?: boolean
    loadingOption?: Record<string, unknown> & {
      persistLoading?: boolean
    }
  }
}
