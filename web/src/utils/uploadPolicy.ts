export interface UploadPolicy {
  maxSize: number
  extensions: string[]
  mimeTypes: string[]
  maxWidth?: number
  maxHeight?: number
}

export type UploadScene = 'image' | 'richtext' | 'attachment'
export type UploadPolicies = Record<UploadScene, UploadPolicy>
export const chooseMediaScene = (file: File): 'image' | 'attachment' | undefined => {
  const extension = file.name.slice(file.name.lastIndexOf('.')).toLowerCase()
  const mime = file.type.toLowerCase()
  if ((extension === '.mp4' && mime === 'video/mp4') ||
    (extension === '.webm' && mime === 'video/webm')) return 'attachment'
  if (fallbackPolicies.image.extensions.includes(extension) &&
    (!mime || fallbackPolicies.image.mimeTypes.includes(mime))) return 'image'
}
export const fallbackPolicies: UploadPolicies = {
  image: { maxSize: 5 * 1024 * 1024, extensions: ['.jpg', '.jpeg', '.png', '.webp', '.gif'], mimeTypes: ['image/jpeg', 'image/png', 'image/webp', 'image/gif'], maxWidth: 8192, maxHeight: 8192 },
  richtext: { maxSize: 10 * 1024 * 1024, extensions: ['.jpg', '.jpeg', '.png', '.webp', '.gif'], mimeTypes: ['image/jpeg', 'image/png', 'image/webp', 'image/gif'], maxWidth: 8192, maxHeight: 8192 },
  attachment: {
    maxSize: 20 * 1024 * 1024,
    extensions: [
      '.jpg', '.jpeg', '.png', '.webp', '.gif', '.pdf', '.txt', '.csv',
      '.doc', '.docx', '.xls', '.xlsx', '.ppt', '.pptx', '.zip', '.mp4', '.webm'
    ],
    mimeTypes: [
      'image/jpeg', 'image/png', 'image/webp', 'image/gif', 'application/pdf',
      'text/plain', 'text/csv', 'application/msword',
      'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
      'application/vnd.ms-excel',
      'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      'application/vnd.ms-powerpoint',
      'application/vnd.openxmlformats-officedocument.presentationml.presentation',
      'application/zip', 'application/x-zip-compressed', 'application/octet-stream',
      'video/mp4', 'video/webm'
    ]
  }
}

export const normalizePolicies = (value: unknown): UploadPolicies => {
  const policies = { ...fallbackPolicies }
  if (!value || typeof value !== 'object') return policies
  for (const scene of Object.keys(policies) as UploadScene[]) {
    const policy = (value as Record<string, unknown>)[scene] as UploadPolicy | undefined
    if (!policy || !Number.isFinite(policy.maxSize) || policy.maxSize <= 0 ||
      !Array.isArray(policy.extensions) || !policy.extensions.length ||
      !policy.extensions.every((extension) => typeof extension === 'string') ||
      !Array.isArray(policy.mimeTypes) || !policy.mimeTypes.length ||
      !policy.mimeTypes.every((mime) => typeof mime === 'string')) continue
    policies[scene] = {
      ...policy,
      extensions: policy.extensions.map((extension) => `.${extension.replace(/^\./, '').toLowerCase()}`),
      mimeTypes: policy.mimeTypes.map((mime) => mime.toLowerCase())
    }
  }
  return policies
}

export const validateUpload = (file: File, policy: UploadPolicy): string | undefined => {
  const extension = file.name.slice(file.name.lastIndexOf('.')).toLowerCase()
  if (extension === '.svg' || file.type.toLowerCase() === 'image/svg+xml') return '不支持上传 SVG 文件'
  if (!policy.extensions.includes(extension)) return '不支持此文件扩展名'
  if (file.type && !policy.mimeTypes.includes(file.type.toLowerCase())) return '不支持此文件类型'
  if (file.size > policy.maxSize) return `文件大小不能超过 ${(policy.maxSize / 1024 / 1024).toFixed(1)} MB`
  if (file.size === 0) return '不能上传空文件'
}

export const validateImageDimensions = (file: File, policy: UploadPolicy): Promise<void> => {
  if (!file.type.startsWith('image/')) return Promise.resolve()
  return new Promise((resolve, reject) => {
    const image = new Image()
    const url = URL.createObjectURL(file)
    const cleanup = () => URL.revokeObjectURL(url)
    image.onload = () => {
      cleanup()
      if ((policy.maxWidth && image.width > policy.maxWidth) ||
        (policy.maxHeight && image.height > policy.maxHeight)) {
        reject(new Error(`图片尺寸不能超过 ${policy.maxWidth || '不限'} × ${policy.maxHeight || '不限'}`))
      } else resolve()
    }
    image.onerror = () => { cleanup(); reject(new Error('无法读取图片，请选择有效图片')) }
    image.src = url
  })
}
