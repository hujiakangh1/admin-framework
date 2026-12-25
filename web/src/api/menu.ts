import { request } from '@/utils/request'
import type { ApiResponse, RecordPayload } from '@/types/api'
import type { BaseMenu, MenuRecord, MenuRoleAssignments } from '@/types/menu'

type MessageResponse = ApiResponse<RecordPayload>

export const asyncMenu = (
  options: { silentError?: boolean } = {}
): Promise<ApiResponse<{ menus: MenuRecord[] }>> =>
  request({ url: '/menu/getMenu', method: 'post', ...options })

export const getMenuList = (
  data: RecordPayload = {}
): Promise<ApiResponse<MenuRecord[]>> =>
  request({ url: '/menu/getMenuList', method: 'post', data })

export const addBaseMenu = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/menu/addBaseMenu', method: 'post', data })

export const getBaseMenuTree = (): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/menu/getBaseMenuTree', method: 'post' })

export const addMenuAuthority = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/menu/addMenuAuthority', method: 'post', data })

export const getMenuAuthority = (data: RecordPayload): Promise<ApiResponse<RecordPayload>> =>
  request({ url: '/menu/getMenuAuthority', method: 'post', data })

export const deleteBaseMenu = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/menu/deleteBaseMenu', method: 'post', data })

export const updateBaseMenu = (data: RecordPayload): Promise<MessageResponse> =>
  request({ url: '/menu/updateBaseMenu', method: 'post', data })

export const getBaseMenuById = (
  data: RecordPayload
): Promise<ApiResponse<{ menu: BaseMenu }>> =>
  request({ url: '/menu/getBaseMenuById', method: 'post', data })

export const getMenuRoles = (menuId: number): Promise<ApiResponse<MenuRoleAssignments>> =>
  request({ url: '/menu/getMenuRoles', method: 'get', params: { menuId } })

export const setMenuRoles = (data: {
  menuId: number
  authorityIds: number[]
}): Promise<MessageResponse> =>
  request({ url: '/menu/setMenuRoles', method: 'post', data })
