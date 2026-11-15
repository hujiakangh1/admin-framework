export default class ImageCompress {
  file: File
  fileSize: number
  maxWH: number

  constructor(file: File, fileSize: number, maxWH = 1920) {
    this.file = file
    this.fileSize = fileSize
    this.maxWH = maxWH // 最大长宽
  }

  compress(): Promise<File> {
    const fileType = this.file.type
    return new Promise<File>((resolve, reject) => {
      if (
        !['image/png', 'image/jpeg', 'image/webp'].includes(fileType) ||
        this.fileSize <= 0 || this.maxWH <= 0
      ) {
        reject(new Error('不支持此图片格式或压缩参数'))
        return
      }
      const reader = new FileReader()
      reader.onerror = () => reject(new Error('读取图片失败'))
      reader.onabort = () => reject(new Error('读取图片已取消'))
      reader.onload = () => {
        const canvas = document.createElement('canvas')
        const img = document.createElement('img')
        img.onerror = () => reject(new Error('图片解码失败'))
        img.onload = async () => {
          try {
            const ctx = canvas.getContext('2d')
            if (!ctx) throw new Error('无法创建图片画布')
            const dimensions = this.dWH(img.width, img.height, this.maxWH)
            canvas.width = dimensions.width
            canvas.height = dimensions.height
            for (let attempt = 0; attempt < 12; attempt++) {
              ctx.clearRect(0, 0, canvas.width, canvas.height)
              ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
              const blob = await new Promise<Blob>((done, fail) => {
                canvas.toBlob(
                  (value) => value ? done(value) : fail(new Error('图片编码失败')),
                  fileType,
                  Math.max(0.4, 0.9 - attempt * 0.08)
                )
              })
              if (blob.type !== fileType) throw new Error('浏览器不支持保留此图片格式')
              if (blob.size <= this.fileSize * 1024) {
                resolve(new File([blob], this.file.name, {
                  type: fileType, lastModified: this.file.lastModified
                }))
                return
              }
              canvas.width = Math.max(1, Math.floor(canvas.width * 0.75))
              canvas.height = Math.max(1, Math.floor(canvas.height * 0.75))
            }
            throw new Error('压缩后图片大小仍超过限制，请选择更小的图片')
          } catch (error) {
            reject(error)
          }
        }
        img.src = reader.result as string
      }
      reader.readAsDataURL(this.file)
    })
  }

  /**
   * 长宽等比缩小
   * 图像的一边(长或宽)为最大目标值
   */
  dWH(srcW: number, srcH: number, dMax: number): { width: number; height: number } {
    const defaults = {
      width: srcW,
      height: srcH
    }
    if (Math.max(srcW, srcH) > dMax) {
      if (srcW > srcH) {
        defaults.width = dMax
        defaults.height = Math.max(1, Math.round(srcH * (dMax / srcW)))
        return defaults
      } else {
        defaults.height = dMax
        defaults.width = Math.max(1, Math.round(srcW * (dMax / srcH)))
        return defaults
      }
    } else {
      return defaults
    }
  }

  fileSizeKB(dataURL: string): number {
    let sizeKB = 0
    sizeKB = Math.round((dataURL.split(',')[1].length * 3) / 4 / 1024)
    return sizeKB
  }

  /**
   * 转为Blob
   */
  dataURLtoBlob(dataURL: string, fileType?: string): Blob {
    const byteString = atob(dataURL.split(',')[1])
    let mimeString = dataURL.split(',')[0].split(':')[1].split(';')[0]
    const ab = new ArrayBuffer(byteString.length)
    const ia = new Uint8Array(ab)
    for (let i = 0; i < byteString.length; i++) {
      ia[i] = byteString.charCodeAt(i)
    }
    if (fileType) {
      mimeString = fileType
    }
    return new Blob([ab], { type: mimeString })
  }
}

const path = import.meta.env.VITE_FILE_API
export const getUrl = (url: string): string => {
  if (/^\/?fileUploadAndDownload\/download\/\d+(?:\?|$)/.test(url)) {
    const api = (import.meta.env.VITE_BASE_API || '').replace(/\/$/, '')
    return `${api}/${url.replace(/^\//, '')}`
  }
  if (url && url.slice(0, 4) !== 'http') {
    if (path === '/') {
      return url
    }
    if (url.slice(0, 1) === '/') {
      return path + url
    }
    return path + '/' + url
  } else {
    return url
  }
}

export const resolvePublicMediaUrl = (value: string): string | undefined => {
  const url = value.trim()
  if (!url || url.startsWith('//') || url.includes('\\')) return undefined

  try {
    const parsed = new URL(url)
    return parsed.protocol === 'https:' || parsed.protocol === 'http:' ? url : undefined
  } catch {
    if (
      !url.startsWith('uploads/file/') ||
      url.split('/').some((segment) => segment === '..')
    ) {
      return undefined
    }
    const resolved = getUrl(url)
    return resolved.startsWith('/') ? resolved : `/${resolved}`
  }
}

const VIDEO_EXTENSIONS = ['.mp4', '.mov', '.webm', '.ogg']
const VIDEO_MIME_TYPES = ['video/mp4', 'video/webm', 'video/ogg']
const IMAGE_MIME_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/gif']

export const isVideoExt = (url?: string): boolean => {
  const urlLower = url?.toLowerCase() || ''
  return urlLower !== '' && VIDEO_EXTENSIONS.some((ext) => urlLower.endsWith(ext))
}

export const isVideoMime = (type?: string): boolean => {
  const typeLower = type?.toLowerCase() || ''
  return typeLower !== '' && VIDEO_MIME_TYPES.includes(typeLower)
}

export const isImageMime = (type?: string): boolean => {
  const typeLower = type?.toLowerCase() || ''
  return typeLower !== '' && IMAGE_MIME_TYPES.includes(typeLower)
}
