import { findSysDictionary } from '@/api/sysDictionary'
import { getDictionaryTreeListByType } from '@/api/sysDictionaryDetail'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { ApiResponse } from '@/types/api'

type DictionaryValue = string | number

interface DictionaryNode {
  label: string
  value: DictionaryValue
  extend?: unknown
  children?: DictionaryNode[]
}

type DictionaryMap = Record<string, DictionaryNode[]>
type TreeResponse = ApiResponse<{ list?: DictionaryNode[] }>
type LegacyResponse = ApiResponse<{
  resysDictionary?: { sysDictionaryDetails?: DictionaryNode[] }
}>

export const useDictionaryStore = defineStore('dictionary', () => {
  const dictionaryMap = ref<DictionaryMap>({})

  const setDictionaryMap = (dictionary: DictionaryMap) => {
    dictionaryMap.value = { ...dictionaryMap.value, ...dictionary }
  }

  const filterTreeByDepth = (
    items: DictionaryNode[],
    currentDepth: number,
    targetDepth: number
  ): DictionaryNode[] => {
    if (targetDepth === 0) return items

    return items.map((item) => {
      if (currentDepth >= targetDepth) {
        return { label: item.label, value: item.value, extend: item.extend }
      }

      return {
        label: item.label,
        value: item.value,
        extend: item.extend,
        children: item.children
          ? filterTreeByDepth(item.children, currentDepth + 1, targetDepth)
          : undefined
      }
    })
  }

  const flattenTree = (items: DictionaryNode[]): DictionaryNode[] => {
    const result: DictionaryNode[] = []
    const traverse = (nodes: DictionaryNode[]) => {
      nodes.forEach((item) => {
        result.push({ label: item.label, value: item.value, extend: item.extend })
        if (item.children?.length) traverse(item.children)
      })
    }
    traverse(items)
    return result
  }

  const normalizeTreeData = (items: DictionaryNode[]): DictionaryNode[] =>
    items.map((item) => ({
      label: item.label,
      value: item.value,
      extend: item.extend,
      children: item.children?.length ? normalizeTreeData(item.children) : undefined
    }))

  const findNodeByValue = (
    items: DictionaryNode[],
    targetValue: DictionaryValue,
    currentDepth = 1,
    maxDepth = 0
  ): DictionaryNode[] | null => {
    for (const item of items) {
      if (item.value === targetValue) {
        if (maxDepth === 0) {
          return item.children ? normalizeTreeData(item.children) : []
        }
        return item.children?.length
          ? filterTreeByDepth(item.children, 1, maxDepth)
          : []
      }

      if (
        item.children?.length &&
        (maxDepth === 0 || currentDepth < maxDepth)
      ) {
        const result = findNodeByValue(
          item.children,
          targetValue,
          currentDepth + 1,
          maxDepth
        )
        if (result !== null) return result
      }
    }
    return null
  }

  const getLegacyDictionary = async (type: string): Promise<DictionaryNode[]> => {
    const response = (await findSysDictionary({ type })) as unknown as LegacyResponse
    if (response.code !== 0) return []

    return (response.data.resysDictionary?.sysDictionaryDetails || []).map((item) => ({
      label: item.label,
      value: item.value,
      extend: item.extend
    }))
  }

  const getDictionary = async (
    type: string,
    depth = 0,
    value: DictionaryValue | null = null
  ): Promise<DictionaryNode[] | undefined> => {
    const cacheKey =
      value === null
        ? depth === 0
          ? `${type}_tree`
          : `${type}_depth_${depth}`
        : `${type}_value_${value}_depth_${depth}`
    const cached = dictionaryMap.value[cacheKey]
    if (cached?.length) return cached

    try {
      const response = (await getDictionaryTreeListByType({ type })) as unknown as TreeResponse
      const tree = response.data?.list
      if (response.code === 0 && tree?.length) {
        let result: DictionaryNode[]
        if (value !== null) {
          const children = findNodeByValue(tree, value, 1, depth)
          if (children === null) return []
          result = depth === 0 ? children : flattenTree(children)
        } else {
          result = depth === 0
            ? normalizeTreeData(tree)
            : flattenTree(filterTreeByDepth(tree, 1, depth))
        }
        setDictionaryMap({ [cacheKey]: result })
        return result
      }
    } catch (error) {
      console.error('Failed to get dictionary data:', error)
    }

    const legacyDictionary = await getLegacyDictionary(type)
    setDictionaryMap({ [cacheKey]: legacyDictionary })
    return legacyDictionary
  }

  return {
    dictionaryMap,
    setDictionaryMap,
    getDictionary
  }
})
