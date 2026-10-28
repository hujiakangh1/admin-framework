/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BASE_API: string
  readonly VITE_BASE_PATH: string
  readonly VITE_SERVER_PORT: string
  readonly VITE_CLI_PORT: string
  readonly VITE_POSITION?: string
  readonly VITE_EDITOR?: string
  readonly VITE_FILE_API?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

declare module '*.vue' {
  import type { DefineComponent } from 'vue'

  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}
