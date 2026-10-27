import { useUserStore } from '@/pinia/modules/user'
import { useRouterStore } from '@/pinia/modules/router'
import getPageTitle from '@/utils/page'
import router from '@/router'
import Nprogress from 'nprogress'
import 'nprogress/nprogress.css'
import { resolveAdminEntry } from '@/router/blogGuard'

// 閰嶇疆 NProgress
Nprogress.configure({
  showSpinner: false,
  ease: 'ease',
  speed: 500
})

// 鐧藉悕鍗曡矾鐢?
const WHITE_LIST = ['Login', 'Init', 'Onboarding']

function isExternalUrl(val) {
  return typeof val === 'string' && /^(https?:)?\/\//.test(val)
}

// 宸ュ叿鍑芥暟锛氱粺涓€璺緞褰掍竴鍖?
function normalizeAbsolutePath(p) {
  const s = '/' + String(p || '')
  return s.replace(/\/+/g, '/')
}

function normalizeRelativePath(p) {
  return String(p || '').replace(/^\/+/, '')
}

// 瀹夊叏娉ㄥ唽锛氫粎鍦ㄨ矾鐢卞悕鏈瓨鍦ㄦ椂娉ㄥ唽椤剁骇璺敱
function addTopLevelIfAbsent(r) {
  if (!router.hasRoute(r.name)) {
    router.addRoute(r)
  }
}

// 灏?n 绾ц彍鍗曟墎骞冲寲涓猴細
// - 甯歌锛氫竴绾?layout + 浜岀骇椤甸潰缁勪欢
// - 鑻ユ煇鑺傜偣 meta.defaultMenu === true锛氳鑺傜偣涓洪《绾э紙涓嶅寘瑁瑰湪 layout 涓嬶級锛屽叾瀛愯妭鐐逛綔涓鸿椤剁骇鐨勪簩绾ч〉闈㈢粍浠?
function addRouteByChildren(route, segments = [], parentName = null) {
  // 璺宠繃澶栭摼鏍硅妭鐐?
  if (isExternalUrl(route?.path) || isExternalUrl(route?.name) || isExternalUrl(route?.component)) {
    return
  }

  // 椤跺眰 layout 浠呯敤浜庢壙杞斤紝涓嶅弬涓庤矾寰勬嫾鎺?
  if (route?.name === 'layout') {
    route.children?.forEach((child) => addRouteByChildren(child, [], null))
    return
  }

  // 濡傛灉鏍囪涓?defaultMenu锛屽垯璇ヨ矾鐢卞簲浣滀负椤剁骇璺敱锛堜笉鍖呰９鍦?layout 涓嬶級
  if (route?.meta?.defaultMenu === true && parentName === null) {
    const fullPath = [...segments, route.path].filter(Boolean).join('/')
    const children = route.children ? [...route.children] : []
    const newRoute = { ...route, path: fullPath }
    delete newRoute.children
    delete newRoute.parent
    // 椤剁骇璺敱浣跨敤缁濆璺緞
    newRoute.path = normalizeAbsolutePath(newRoute.path)

    // 鑻ュ凡瀛樺湪鍚屽悕璺敱鍒欐暣浣撹烦杩囷紙涔嬪墠搴斿凡澶勭悊杩囧叾瀛愯妭鐐癸級
    if (router.hasRoute(newRoute.name)) return
    addTopLevelIfAbsent(newRoute)

    // 鑻ヨ defaultMenu 鑺傜偣浠嶆湁瀛愯妭鐐癸紝缁х画閫掑綊澶勭悊鍏跺瓙鑺傜偣锛堟寕杞藉埌璇ラ《绾ц矾鐢变笅锛?
    if (children.length) {
      // 閲嶇疆鐗囨锛屼娇鍏舵垚涓洪《绾т笅鐨勪簩绾х浉瀵硅矾寰?
      children.forEach((child) => addRouteByChildren(child, [], newRoute.name))
    }
    return
  }

  // 杩樻湁瀛愯妭鐐癸紝缁х画鍚戜笅鏀堕泦璺緞鐗囨锛堝拷鐣ュ閾剧墖娈碉級
  if (route?.children && route.children.length) {
    if(!parentName){
      const firstChild = route.children[0]
      if (firstChild) {
         const fullParentPath = [...segments, route.path].filter(Boolean).join('/')
         const redirectPath = normalizeRelativePath(
           [fullParentPath, firstChild.path].filter(Boolean).join('/')
         )
         const parentRoute = {
           path: normalizeRelativePath(fullParentPath),
           name: route.name, // 淇濈暀鐖剁骇鍚嶇О锛屼互渚?defaultRouter 鍙互鎸囧悜瀹?
           meta: route.meta,
           redirect: "/layout/" + redirectPath,
         }
         router.addRoute('layout', parentRoute)
       }
    }
    const nextSegments = isExternalUrl(route.path) ? segments : [...segments, route.path]
    route.children.forEach((child) => addRouteByChildren(child, nextSegments, parentName))
    return
  }

  // 鍙跺瓙鑺傜偣锛氭敞鍐屼负鍏剁埗锛坉efaultMenu 椤剁骇鎴?layout锛夌殑浜岀骇瀛愯矾鐢?
  const fullPath = [...segments, route.path].filter(Boolean).join('/')
  const newRoute = { ...route, path: fullPath }
  delete newRoute.children
  delete newRoute.parent
  // 瀛愯矾鐢变娇鐢ㄧ浉瀵硅矾寰勶紝閬垮厤 /layout/layout/... 鐨勯棶棰?
  newRoute.path = normalizeRelativePath(newRoute.path)

  if (parentName) {
    // 鎸傝浇鍒?defaultMenu 椤剁骇璺敱涓?
    router.addRoute(parentName, newRoute)
  } else {
    // 甯歌锛氭寕杞藉埌 layout 涓?
    router.addRoute('layout', newRoute)
  }
}

// 澶勭悊璺敱鍔犺浇
const setupRouter = async (userStore) => {
  try {
    const routerStore = useRouterStore()
    await userStore.GetUserInfo()
    await routerStore.SetAsyncRouter()

    // 纭繚鍏堟敞鍐岀埗绾?layout
    const baseRouters = routerStore.asyncRouters || []
    const layoutRoute = baseRouters[0]
    if (layoutRoute?.name === 'layout' && !router.hasRoute('layout')) {
      const bareLayout = { ...layoutRoute, children: [] }
      router.addRoute(bareLayout)
    }

    // 鎵佸钩鍖栵細灏?layout.children 涓庡叾浣欓《灞傚紓姝ヨ矾鐢变竴骞朵綔涓轰簩绾у瓙璺敱娉ㄥ唽鍒?layout 涓?
    const toRegister = []
    if (layoutRoute?.children?.length) {
      toRegister.push(...layoutRoute.children)
    }
    if (baseRouters.length > 1) {
      baseRouters.slice(1).forEach((r) => {
        if (r?.name !== 'layout') toRegister.push(r)
      })
    }
  toRegister.forEach((r) => addRouteByChildren(r, [], null))
    return true
  } catch (error) {
    if (error?.response?.status === 401) {
      await userStore.ClearStorage()
      if (router.currentRoute.value.name !== 'Login') {
        await router.replace({ name: 'Login' })
      }
      return false
    }
    console.error('Setup router failed:', error)
    return false
  }
}

// 绉婚櫎鍔犺浇鍔ㄧ敾
const removeLoading = () => {
  const element = document.getElementById('gva-loading-box')
  element?.remove()
}


// 璺敱瀹堝崼
router.beforeEach(async (to, from) => {
  const userStore = useUserStore()
  const routerStore = useRouterStore()
  const token = userStore.token

  Nprogress.start()

  // 澶勭悊鍏冩暟鎹拰缂撳瓨
  to.meta.matched = [...to.matched]
  await routerStore.handleKeepAlive(to)
  // 璁剧疆椤甸潰鏍囬
  document.title = getPageTitle(to.meta.title, to)
  if (to.matched.some((record) => record.meta.public === true)) {
    return true
  }
  if (to.meta.adminEntry) {
    return resolveAdminEntry(token, to.fullPath, Boolean(routerStore.asyncRouterFlag),
      () => setupRouter(userStore), () => {
        const name = userStore.userInfo.authority.defaultRouter
        return name && router.hasRoute(name) ? name : undefined
      })
  }
  if (to.meta.client) {
    return true
  }

  // 鐧藉悕鍗曡矾鐢卞鐞?
  if (WHITE_LIST.includes(to.name)) {
    if (token) {
      if(!routerStore.asyncRouterFlag){
        await setupRouter(userStore)
      }
      if(userStore.userInfo.authority.defaultRouter){
        return { name: userStore.userInfo.authority.defaultRouter }
      }
    }
    return  true
  }

  // 闇€瑕佺櫥褰曠殑璺敱澶勭悊
  if (token) {
    // 澶勭悊闇€瑕佽烦杞埌棣栭〉鐨勬儏鍐?
    if (sessionStorage.getItem('needToHome') === 'true') {
      sessionStorage.removeItem('needToHome')
      if (!routerStore.asyncRouterFlag && !(await setupRouter(userStore))) return false
      const name = userStore.userInfo.authority.defaultRouter
      return name && router.hasRoute(name) ? { name } : { path: '/layout/404' }
    }

    // 澶勭悊寮傛璺敱
    if (!routerStore.asyncRouterFlag && !WHITE_LIST.includes(from.name)) {
      if (!(await setupRouter(userStore))) return false
      // Re-resolve by path after adding routes; the old normalized `to.name`
      // still points at AdminLayoutFallback on a direct page refresh.
      return { path: to.path, query: to.query, hash: to.hash, replace: true }
    }

    if (to.name === 'AdminLayoutFallback') {
      return { path: '/layout/404' }
    }
    return to.matched.length ? true : { path: '/layout/404' }
  }

  // 鏈櫥褰曡烦杞櫥褰曢〉
  return {
    name: 'Login',
    query: {
      redirect: to.fullPath
    }
  }
})

// 璺敱鍔犺浇瀹屾垚
router.afterEach(() => {
  document.querySelector('.main-cont.main-right')?.scrollTo(0, 0)
  Nprogress.done()
})

// 璺敱閿欒澶勭悊
router.onError((error) => {
  console.error('Router error:', error)
  Nprogress.remove()
})

// Remove the initial loading animation.
removeLoading()
