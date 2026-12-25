import packageInfo from '../../package.json'

export interface IconLogEntry {
  key: string
  label: string
}

export interface AdminConfig {
  /** 管理后台名称：用于后台页头、登录页与后台页面标题 */
  appName: string
  /** 个人品牌站名称：仅用于公开博客页面标题 */
  blogName: string
  /** 个人品牌站描述：与 index.html 中的站点描述一致，离开文章后恢复 */
  blogDescription: string
  showViteLogo: boolean
  keepAliveTabs: boolean
  logs: IconLogEntry[]
}

const greenText = (text: string) => `[32m${text}[0m`

export const config: AdminConfig = {
  appName: '管理后台',
  blogName: 'ERP工程手记',
  blogDescription:
    '金蝶云星空 ERP 工程师的技术笔记与项目实践，记录 BOS 二次开发、系统集成与流程优化。',
  showViteLogo: true,
  keepAliveTabs: false,
  logs: []
}

export const viteLogo = (env: Record<string, string | undefined>) => {
  if (!config.showViteLogo) return

  console.log(greenText(`> Product: ${config.appName}`))
  console.log(greenText(`> Version: v${packageInfo.version}`))
  if (env.VITE_SERVER_PORT) {
    console.log(greenText(`> API docs: http://127.0.0.1:${env.VITE_SERVER_PORT}/swagger/index.html`))
  }
  if (env.VITE_CLI_PORT) {
    console.log(greenText(`> Web dev server: http://127.0.0.1:${env.VITE_CLI_PORT}`))
  }
  console.log('\n')
}

export default config
