import type { AxiosResponse } from 'axios'
import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'

// fetchExcel gets a file that the server makes. A refusal is JSON inside the
// blob.
export async function fetchExcel(url: string, params: Record<string, unknown>) {
  const response = await request<AxiosResponse<Blob>>({
    url,
    method: 'get',
    params,
    responseType: 'blob'
  })
  if (response.data.type.includes('json')) {
    const reply = JSON.parse(await response.data.text()) as ApiResponse
    throw new Error(reply.msg)
  }
  const name = String(response.headers['content-disposition'] ?? '').split(
    "UTF-8''"
  )[1]
  return {
    blob: response.data,
    name: name ? decodeURIComponent(name) : 'download.xlsx'
  }
}

export function saveFile({ blob, name }: { blob: Blob; name: string }) {
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
