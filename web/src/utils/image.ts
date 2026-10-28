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
    // 压缩
    const fileType = this.file.type
    const fileSize = this.file.size / 1024
    return new Promise<File>((resolve) => {
      const reader = new FileReader()
      reader.readAsDataURL(this.file)
      reader.onload = () => {
        const canvas = document.createElement('canvas')
        const img = document.createElement('img')
        img.src = reader.result as string
        img.onload = () => {
          const ctx = canvas.getContext('2d')
          if (!ctx) return
          const _dWH = this.dWH(img.width, img.height, this.maxWH)
          canvas.width = _dWH.width
          canvas.height = _dWH.height

          // 清空后, 重写画布
          ctx.clearRect(0, 0, canvas.width, canvas.height)
          ctx.drawImage(img, 0, 0, canvas.width, canvas.height)

          const newImgData = canvas.toDataURL(fileType, 0.9)

          // 压缩宽高后的图像大小
          const newImgSize = this.fileSizeKB(newImgData)

          if (newImgSize > this.fileSize) {
            console.log('图片尺寸太大!' + fileSize + ' >> ' + newImgSize)
          }

          const blob = this.dataURLtoBlob(newImgData, fileType)
          const nfile = new File([blob], this.file.name)
          resolve(nfile)
        }
      }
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
        defaults.height = Math.round(srcH * (dMax / srcW))
        return defaults
      } else {
        defaults.height = dMax
        defaults.width = Math.round(srcW * (dMax / srcH))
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
const IMAGE_MIME_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/svg+xml']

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
