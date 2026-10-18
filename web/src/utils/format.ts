import { formatTimeToStr } from '@/utils/date'
import { getDict, type DictOption } from '@/utils/dictionary'
import { ref } from 'vue'
import { getUrl } from './image'

export const formatBoolean = (bool: boolean | null | undefined): string => {
  if (bool !== null) {
    return bool ? '是' : '否'
  } else {
    return ''
  }
}

export const formatDate = (time: string | number | Date | null): string => {
  if (time !== null && time !== '') {
    const date = new Date(time)
    return formatTimeToStr(date, 'yyyy-MM-dd hh:mm:ss')
  } else {
    return ''
  }
}

interface TreeOption {
  value: unknown
  label?: string
  children?: TreeOption[]
}

const findInTree = (nodes: TreeOption[] | null | undefined, targetValue: unknown): TreeOption | null => {
  if (!nodes || !Array.isArray(nodes)) return null

  for (const item of nodes) {
    if (item.value === targetValue) {
      return item
    }
    if (item.children && Array.isArray(item.children)) {
      const found = findInTree(item.children, targetValue)
      if (found) return found
    }
  }
  return null
}

export const filterDict = (
  value: unknown,
  options: TreeOption[] | null | undefined
): string | null | undefined => {
  const rowLabel = findInTree(options, value)
  return rowLabel && rowLabel.label
}

export const filterDataSource = (
  dataSource: TreeOption[] | null | undefined,
  value: unknown
): string | undefined | (string | undefined)[] => {
  if (Array.isArray(value)) {
    return value.map((item) => {
      const rowLabel = findInTree(dataSource, item)
      return rowLabel?.label
    })
  }

  const rowLabel = findInTree(dataSource, value)
  return rowLabel?.label
}

export const getDictFunc = async (type: string): Promise<DictOption[]> => {
  const dicts = await getDict(type)
  return dicts
}

export const ReturnArrImg = (arr: string | string[]): string[] => {
  const imgArr: string[] = []
  if (arr instanceof Array) {
    // 如果是数组类型
    for (const arrKey in arr) {
      imgArr.push(getUrl(arr[arrKey]))
    }
  } else {
    imgArr.push(getUrl(arr))
  }
  return imgArr
}

export const returnArrImg = ReturnArrImg

export const onDownloadFile = (url: string): void => {
  window.open(getUrl(url))
}

const colorToHex = (u: string): number[] => {
  const e = (u.replace('#', '').match(/../g) || []).map((v) => parseInt(v, 16))
  return e
}

const hexToColor = (u: number, e: number, t: number): string => {
  const a = [u.toString(16), e.toString(16), t.toString(16)]
  for (let n = 0; n < 3; n++) a[n].length === 1 && (a[n] = `0${a[n]}`)
  return `#${a.join('')}`
}

const generateAllColors = (u: string, e: number): string => {
  const t = colorToHex(u)
  const target = [10, 10, 30]
  for (let a = 0; a < 3; a++) t[a] = Math.floor(t[a] * (1 - e) + target[a] * e)
  return hexToColor(t[0], t[1], t[2])
}

const generateAllLightColors = (u: string, e: number): string => {
  const t = colorToHex(u)
  const target = [240, 248, 255] // RGB for blue white color
  for (let a = 0; a < 3; a++) t[a] = Math.floor(t[a] * (1 - e) + target[a] * e)
  return hexToColor(t[0], t[1], t[2])
}

function addOpacityToColor(u: string, opacity: number): string {
  const t = colorToHex(u)
  return `rgba(${t[0]}, ${t[1]}, ${t[2]}, ${opacity})`
}

export const setBodyPrimaryColor = (primaryColor: string, darkMode: string): void => {
  let fmtColorFunc = generateAllColors
  if (darkMode === 'light') {
    fmtColorFunc = generateAllLightColors
  }

  document.documentElement.style.setProperty('--el-color-primary', primaryColor)
  document.documentElement.style.setProperty(
    '--el-color-primary-bg',
    addOpacityToColor(primaryColor, 0.4)
  )
  for (let times = 1; times <= 2; times++) {
    document.documentElement.style.setProperty(
      `--el-color-primary-dark-${times}`,
      fmtColorFunc(primaryColor, times / 10)
    )
  }
  for (let times = 1; times <= 10; times++) {
    document.documentElement.style.setProperty(
      `--el-color-primary-light-${times}`,
      fmtColorFunc(primaryColor, times / 10)
    )
  }
  document.documentElement.style.setProperty(
    '--el-menu-hover-bg-color',
    addOpacityToColor(primaryColor, 0.2)
  )
}

const baseUrl = ref<string>(import.meta.env.VITE_BASE_API)

export const getBaseUrl = (): string => {
  return baseUrl.value === '/' ? '' : baseUrl.value
}

export const CreateUUID = (): string => {
  let d = new Date().getTime()
  if (window.performance && typeof window.performance.now === 'function') {
    d += performance.now()
  }
  return '00000000-0000-0000-0000-000000000000'.replace(/0/g, () => {
    const r = (d + Math.random() * 16) % 16 | 0 // d是随机种子
    d = Math.floor(d / 16)
    return r.toString(16)
  })
}
