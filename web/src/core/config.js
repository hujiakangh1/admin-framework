import packageInfo from '../../package.json'

const greenText = (text) => `[32m${text}[0m`

export const config = {
  appName: 'GVA Framework Admin',
  showViteLogo: true,
  keepAliveTabs: false,
  logs: []
}

export const viteLogo = (env) => {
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
