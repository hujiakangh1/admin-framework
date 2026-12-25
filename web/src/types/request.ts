import 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** Anonymous portal transport: no credentials, loading overlay or admin errors. */
    publicRequest?: boolean
    donNotShowLoading?: boolean
    /** The caller reports failures itself: no toast and no error dialog. */
    silentError?: boolean
    loadingOption?: Record<string, unknown> & {
      persistLoading?: boolean
    }
  }
}
