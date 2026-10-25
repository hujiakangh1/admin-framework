import { useDictionaryStore } from '@/pinia/modules/dictionary'

export interface DictOption {
  value: string | number
  label: string
  children?: DictOption[]
  [key: string]: unknown
}

interface GetDictOptions {
  /** 指定获取字典的深度，默认为0（完整树形结构） */
  depth?: number
  /** 指定节点的value，获取该节点的children，默认为null */
  value?: string | number | null
}

/**
 * 生成字典缓存key
 */
const generateCacheKey = (
  type: string,
  depth: number,
  value: string | number | null | undefined
): string => {
  if (value !== null && value !== undefined) {
    return `${type}_value_${value}_depth_${depth}`
  }
  return depth === 0 ? `${type}_tree` : `${type}_depth_${depth}`
}

/**
 * 获取字典数据
 * @param type 字典类型，必填
 * @param options 可选参数（depth / value）
 * @example
 * // 获取完整的字典树形结构
 * const dictTree = await getDict('user_status')
 *
 * // 获取指定深度的扁平化字典数据
 * const dictFlat = await getDict('user_status', { depth: 2 })
 *
 * // 获取指定节点的children
 * const children = await getDict('user_status', { value: 'active' })
 */
export const getDict = async (
  type: string,
  options: GetDictOptions = {
    depth: 0,
    value: null
  }
): Promise<DictOption[]> => {
  // 参数验证
  if (!type || typeof type !== 'string') {
    console.warn('getDict: type参数必须是非空字符串')
    return []
  }

  if (typeof options.depth !== 'number' || options.depth < 0) {
    console.warn('getDict: depth参数必须是非负数')
    options.depth = 0
  }

  try {
    const dictionaryStore = useDictionaryStore()

    // 调用store方法获取字典数据
    await dictionaryStore.getDictionary(type, options.depth, options.value)

    // 生成缓存key
    const cacheKey = generateCacheKey(type, options.depth, options.value)

    // 从缓存中获取数据
    const result = dictionaryStore.dictionaryMap[cacheKey]

    // 返回数据，确保返回数组
    return Array.isArray(result) ? (result as DictOption[]) : []
  } catch (error) {
    console.error('getDict: 获取字典数据失败', { type, options, error })
    return []
  }
}

//  字典文字展示方法
export const showDictLabel = (
  dict: DictOption[] | null | undefined,
  code: string | number,
  keyCode = 'value',
  valueCode = 'label'
): string => {
  if (!dict) {
    return ''
  }
  const dictMap: Record<string, unknown> = {}
  dict.forEach((item) => {
    if (Reflect.has(item, keyCode) && Reflect.has(item, valueCode)) {
      dictMap[String(item[keyCode])] = item[valueCode]
    }
  })
  const key = String(code)
  return Reflect.has(dictMap, key) ? String(dictMap[key]) : ''
}
