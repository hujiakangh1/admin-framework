import type { UploadUserFile } from 'element-plus'
import type { FileRecord } from '@/types/file'

export interface ManagedAttachment extends UploadUserFile {
  fileId?: number
  fileStatus?: string
  visibility?: 'public' | 'private'
}

export interface AttachmentLink {
  name: string
  url: string
  fileId?: number
  visibility?: 'public' | 'private'
}

export const resolveAttachmentDownload = (file: AttachmentLink):
  { kind: 'public'; url: string } | { kind: 'private'; fileId: number } => {
  const route = file.url.match(/\/fileUploadAndDownload\/download\/(\d+)(?:[?#]|$)/)
  if (file.visibility !== 'private' && !route) return { kind: 'public', url: file.url }
  const fileId = file.fileId || Number(route?.[1])
  if (!Number.isSafeInteger(fileId) || fileId <= 0) throw new Error('缺少附件标识，无法下载')
  return { kind: 'private', fileId }
}

export const removeUpload = (files: ManagedAttachment[], uid: number): ManagedAttachment[] =>
  files.filter((file) => file.uid !== uid)

export const completeUpload = (files: ManagedAttachment[], uid: number, file: FileRecord): ManagedAttachment[] =>
  files.map((entry) => entry.uid === uid ? {
    uid,
    name: file.name,
    url: file.url,
    fileId: file.fileId || file.ID,
    status: 'success',
    fileStatus: file.status,
    visibility: file.visibility
  } : entry)
