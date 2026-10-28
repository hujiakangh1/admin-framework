import { createSysError } from '@/api/system/sysError'

interface FrontendErrorInfo {
  type: string
  message: string
  stack: string
  component?: { name?: string }
  vueInfo?: string
  source?: string
  lineno?: number
  colno?: number
}

function sendErrorTip(errorInfo: FrontendErrorInfo) {
  setTimeout(() => {
    const errorData = {
      form: errorInfo.type,
      info: `${errorInfo.message}\nStack: ${errorInfo.stack}${errorInfo.component ? `\nComponent: ${errorInfo.component.name || 'Unknown'}` : ''}${errorInfo.vueInfo ? `\nVue Info: ${errorInfo.vueInfo}` : ''}${errorInfo.source ? `\nSource: ${errorInfo.source}:${errorInfo.lineno}:${errorInfo.colno}` : ''}`,
      level: 'error',
      solution: null
    }

    createSysError(errorData).catch((apiErr: unknown) => {
      console.error('Failed to create error record:', apiErr)
    })
  }, 0)
}

window.addEventListener('unhandledrejection', (event: PromiseRejectionEvent) => {
  const reason: unknown = event.reason
  const stack =
    reason !== null &&
    (typeof reason === 'object' || typeof reason === 'function') &&
    'stack' in reason
      ? reason.stack
      : undefined

  sendErrorTip({
    type: '前端',
    message: `错误信息: ${String(reason)}`,
    stack: `调用栈: ${String(stack || '没有调用栈信息')}`
  })
})
