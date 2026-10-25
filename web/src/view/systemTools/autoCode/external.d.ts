// Minimal contracts for the external APIs used by the auto-code views.
declare module 'sortablejs' {
  interface SortEvent {
    newIndex?: number
    oldIndex?: number
  }

  interface SortOptions {
    draggable?: string
    handle?: string
    onEnd?: (_event: SortEvent) => void | Promise<void>
  }

  const Sortable: {
    create: (_element: HTMLElement, _options: SortOptions) => unknown
  }
  export default Sortable
}

declare module 'vue3-sfc-loader' {
  interface LoaderOptions {
    moduleCache: Record<string, unknown>
    getFile: (_url: string) => Promise<{
      type: string
      getContentData: () => string
    }>
    addStyle: (_text: string) => unknown
    handleModule?: (
      _type: string,
      _source: string,
      _path: string,
      _options: LoaderOptions
    ) => undefined
    log?: (_type: string, ..._args: unknown[]) => void
  }

  export function loadModule(
    _path: string,
    _options: LoaderOptions
  ): Promise<import('vue').Component | { default: import('vue').Component }>
}
