import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'

// 发送测试邮件
export const emailTest = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/email/emailTest', method: 'post', data })
