import { ElMessage } from 'element-plus'

// API 文档仅供本地开发使用，不随生产构建开放。
export const apiDocsEnabled: boolean = import.meta.env.DEV

export const isApiDocsUrl = (url: string): boolean => {
  try {
    const target = new URL(url, window.location.origin)
    return (
      target.origin === window.location.origin &&
      /^\/(?:api\/)?swagger(?:\/|$)/i.test(target.pathname)
    )
  } catch {
    return false
  }
}

export const toDoc = (url: string): void => {
  if (!apiDocsEnabled && isApiDocsUrl(url)) {
    ElMessage.info('生产环境未开放 API 文档，请在开发环境查看。')
    return
  }
  window.open(url, '_blank', 'noopener,noreferrer')
}

export const openApiDocs = (): void => toDoc('/swagger/index.html')
