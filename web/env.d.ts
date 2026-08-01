/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_BASE_API: string
  readonly VITE_BASE_PATH: string
  readonly VITE_SERVER_PORT: string
  readonly VITE_CLI_PORT: string
  readonly VITE_POSITION?: string
  readonly VITE_EDITOR?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

declare module '*.vue' {
  import type { DefineComponent } from 'vue'

  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

declare module 'vite-auto-import-svg' {
  import type { PluginOption } from 'vite'

  export function svgBuilder(
    includes: string[],
    base: string,
    outDir: string,
    assetDir: string,
    mode: string
  ): PluginOption
}

declare module 'vite-check-multiple-dom' {
  import type { PluginOption } from 'vite'

  const vueRootValidator: () => PluginOption
  export default vueRootValidator
}
