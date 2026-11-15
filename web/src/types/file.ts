export interface FileRecord {
  ID?: number
  fileId?: number
  name: string
  classId: number
  url: string
  tag: string
  key: string
  size?: number
  mime?: string
  visibility?: 'public' | 'private'
  status?: string
  thumbnailUrl?: string
  ownerId?: number
  storage?: string
  [key: string]: unknown
}

export interface FileSearch {
  page: number
  pageSize: number
  classId: number
  keyword?: string | null
}

export interface FilePageResult {
  list: FileRecord[]
  total: number
  page: number
  pageSize: number
}

export interface UploadFileResult {
  file: FileRecord
}
