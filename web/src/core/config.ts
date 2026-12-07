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
  showViteLogo: boolean
  keepAliveTabs: boolean
  logs: IconLogEntry[]
}

const greenText = (text: string) => `[32m${text}[0m`

export const config: AdminConfig = {
  appName: 'GVA Framework Admin',
  blogName: 'ERP工程手记',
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
