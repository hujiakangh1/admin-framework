import { request } from '@/utils/request'
import type { ApiResponse } from '@/types/api'

type EmailPayload = { to: string; subject: string; body: string }
// @Tags System
// @Summary 发送测试邮件
// @Security ApiKeyAuth
// @Produce  application/json
// @Success 200 {string} string "{"success":true,"data":{},"msg":"发送成功"}"
// @Router /email/emailTest [post]
export const emailTest = (data?: EmailPayload) => {
  return request<ApiResponse<unknown>>({
    url: '/email/emailTest',
    method: 'post',
    data
  })
}

// @Tags System
// @Summary 发送邮件
// @Security ApiKeyAuth
// @Produce  application/json
// @Param data body email_response.Email true "发送邮件必须的参数"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"发送成功"}"
// @Router /email/sendEmail [post]
export const sendEmail = (data: EmailPayload) => {
  return request<ApiResponse<unknown>>({
    url: '/email/sendEmail',
    method: 'post',
    data
  })
}
