import 'vue-router'

/**
 * 项目实际使用的路由 meta 字段声明
 * （vue-router 的 RouteMeta 默认仅有 unknown 索引签名，此处补充具体字段类型）
 */
declare module 'vue-router' {
  export interface RouteMeta {
    /** 页面标题 */
    title?: string
    /** 组件源码路径（asyncRouter 动态注册时写入） */
    path?: string
    icon?: string
    keepAlive?: boolean
    defaultMenu?: boolean
    hidden?: boolean
    /** 页面级按钮权限 */
    btns?: unknown
    closeTab?: boolean
    activeName?: string
    transitionType?: string
    /** 仅前端路由，无需登录 */
    client?: boolean
    /** 公开门户路由；不得触发后台鉴权或动态菜单初始化。 */
    public?: boolean
    /** /admin 受保护入口；守卫负责加载菜单后跳转到权限首页。 */
    adminEntry?: boolean
    /** 当前匹配的路由记录（permission 守卫写入） */
    matched?: unknown
  }
}
