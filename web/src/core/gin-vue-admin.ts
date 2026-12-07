/*
 * GVA Framework Admin web framework bootstrap
 *
 * */
// 加载网站配置文件夹
import { register } from './global'
import packageInfo from '../../package.json'
import type { App, Plugin } from 'vue'

export default {
  install: (app: App) => {
    register(app)
    console.log(`
       Welcome to GVA Framework Admin
       Version:v${packageInfo.version}
       API docs:http://127.0.0.1:${import.meta.env.VITE_SERVER_PORT}/swagger/index.html
       Frontend:http://127.0.0.1:${import.meta.env.VITE_CLI_PORT}
       License: Apache License 2.0 (see LICENSE and THIRD_PARTY_NOTICES.md)
    `)
  }
} satisfies Plugin
