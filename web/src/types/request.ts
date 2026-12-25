import 'axios'

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** Anonymous portal transport: no credentials, loading overlay or admin errors. */
    publicRequest?: boolean
    donNotShowLoading?: boolean
    /** The caller shows failures itself; an expired login is still reported. */
    quietError?: boolean
    loadingOption?: Record<string, unknown> & {
      persistLoading?: boolean
    }
  }
}
