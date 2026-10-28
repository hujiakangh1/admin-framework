declare module 'nprogress' {
  interface NProgressOptions {
    minimum?: number
    easing?: string
    ease?: string
    speed?: number
    trickle?: boolean
    trickleSpeed?: number
    showSpinner?: boolean
    barSelector?: string
    spinnerSelector?: string
    parent?: string
    template?: string
    positionUsing?: string
  }

  interface NProgress {
    configure(options: Partial<NProgressOptions>): NProgress
    start(): NProgress
    done(force?: boolean): NProgress
    set(n: number): NProgress
    inc(amount?: number): NProgress
    remove(): void
  }

  const nprogress: NProgress
  export default nprogress
}
