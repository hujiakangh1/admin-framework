import type { AxiosRequestConfig } from 'axios'
import { request } from '@/utils/request'
import type { ApiResponse, PageInfo } from '@/types/api'
import type { AttachmentLink } from '@/utils/managedAttachments'

export type Info = {
  ID?: number
  CreatedAt?: string
  title: string
  content: string
  userID?: number
  attachments: (AttachmentLink & { uid?: number })[]
}
export type InfoQuery = PageInfo & { startCreatedAt?: Date; endCreatedAt?: Date }
export type InfoDataSource = { userID?: { label: string; value: number }[] }

// @Tags Info
// @Summary 创建公告
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data body model.Info true "创建公告"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"创建成功"}"
// @Router /info/createInfo [post]
export const createInfo = (data: Info) => {
  return request<ApiResponse<unknown>>({
    url: '/info/createInfo',
    method: 'post',
    data
  })
}

// @Tags Info
// @Summary 删除公告
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data body model.Info true "删除公告"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"删除成功"}"
// @Router /info/deleteInfo [delete]
export const deleteInfo = (params: { ID: number }) => {
  return request<ApiResponse<unknown>>({
    url: '/info/deleteInfo',
    method: 'delete',
    params
  })
}

// @Tags Info
// @Summary 批量删除公告
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data body request.IdsReq true "批量删除公告"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"删除成功"}"
// @Router /info/deleteInfo [delete]
export const deleteInfoByIds = (params: { IDs: number[] }) => {
  return request<ApiResponse<unknown>>({
    url: '/info/deleteInfoByIds',
    method: 'delete',
    params
  })
}

// @Tags Info
// @Summary 更新公告
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data body model.Info true "更新公告"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"更新成功"}"
// @Router /info/updateInfo [put]
export const updateInfo = (data: Info) => {
  return request<ApiResponse<unknown>>({
    url: '/info/updateInfo',
    method: 'put',
    data
  })
}

// @Tags Info
// @Summary 用id查询公告
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data query model.Info true "用id查询公告"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"查询成功"}"
// @Router /info/findInfo [get]
export const findInfo = (params: { ID: number | string | (string | null)[] }) => {
  return request<ApiResponse<Info>>({
    url: '/info/findInfo',
    method: 'get',
    params
  })
}

// @Tags Info
// @Summary 分页获取公告列表
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Param data query request.PageInfo true "分页获取公告列表"
// @Success 200 {string} string "{"success":true,"data":{},"msg":"获取成功"}"
// @Router /info/getInfoList [get]
export const getInfoList = (
  params: InfoQuery,
  options: Pick<AxiosRequestConfig, 'donNotShowLoading' | 'silentError'> = {}
) => {
  return request<ApiResponse<{ list: (Info & { ID: number })[]; total: number; page: number; pageSize: number }>>({
    url: '/info/getInfoList',
    method: 'get',
    params,
    ...options
  })
}
// @Tags Info
// @Summary 获取数据源
// @Security ApiKeyAuth
// @accept application/json
// @Produce application/json
// @Success 200 {string} string "{"success":true,"data":{},"msg":"查询成功"}"
// @Router /info/findInfoDataSource [get]
export const getInfoDataSource = () => {
  return request<ApiResponse<InfoDataSource>>({
    url: '/info/getInfoDataSource',
    method: 'get'
  })
}
