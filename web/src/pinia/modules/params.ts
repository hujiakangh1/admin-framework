import { getSysParam } from '@/api/sysParams'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { ApiResponse } from '@/types/api'

type ParamsMap = Record<string, unknown>

export const useParamsStore = defineStore('params', () => {
  const paramsMap = ref<ParamsMap>({})

  const setParamsMap = (params: ParamsMap) => {
    paramsMap.value = { ...paramsMap.value, ...params }
  }

  const getParams = async (key: string): Promise<unknown> => {
    const cached = paramsMap.value[key]
    if (Array.isArray(cached) && cached.length) {
      return cached
    }

    const response = (await getSysParam({ key })) as unknown as ApiResponse<{
      value: unknown
    }>
    if (response.code === 0) {
      setParamsMap({ [key]: response.data.value })
      return paramsMap.value[key]
    }

    return undefined
  }

  return {
    paramsMap,
    setParamsMap,
    getParams
  }
})
