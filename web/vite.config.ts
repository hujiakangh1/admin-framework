import legacyPlugin from '@vitejs/plugin-legacy'
import { viteLogo } from './src/core/config'
import Banner from 'vite-plugin-banner'
import path from 'node:path'
import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import vuePlugin from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import VueFilePathPlugin from './vitePlugin/componentName/index.js'
import { svgBuilder } from 'vite-auto-import-svg'
import vueRootValidator from 'vite-check-multiple-dom'
import { AddSecret } from './vitePlugin/secret'
import UnoCSS from '@unocss/vite'

const rootDir = fileURLToPath(new URL('.', import.meta.url))

/**
 * 从模块 id 中解析顶层包名，兼容 pnpm 的嵌套路径
 * node_modules/.pnpm/element-plus@2.x/node_modules/element-plus/es/... -> element-plus
 * node_modules/.pnpm/@vue-office+pdf@2.x/node_modules/@vue-office/pdf/lib/... -> @vue-office/pdf
 */
function getPackageName(id: string): string | null {
  const parts = id.split(/[\\/]node_modules[\\/]/)
  const last = parts[parts.length - 1]
  const segs = last.split(/[\\/]/).filter(Boolean)
  if (!segs.length) return null
  if (segs[0].startsWith('@') && segs.length > 1) return `${segs[0]}/${segs[1]}`
  return segs[0]
}

export default defineConfig(({ mode }) => {
  AddSecret('')
  const env = loadEnv(mode, process.cwd()) as ImportMetaEnv
  viteLogo(env)

  const timestamp = Date.now()
  const base = '/'
  const outDir = 'dist'

  return {
    base,
    root: './',
    publicDir: 'public',
    resolve: {
      alias: {
        '@': path.resolve(rootDir, 'src'),
        vue$: 'vue/dist/vue.runtime.esm-bundler.js'
      }
    },
    css: {
      preprocessorOptions: {
        scss: {
          api: 'modern-compiler'
        }
      }
    },
    server: {
      open: true,
      port: Number(env.VITE_CLI_PORT),
      proxy: {
        // swagger 文档由后端服务提供，前端页面里的 /swagger 相对路径统一代理到后端
        '/swagger': {
          target: `${env.VITE_BASE_PATH}:${env.VITE_SERVER_PORT}/`,
          changeOrigin: true
        },
        [env.VITE_BASE_API]: {
          target: `${env.VITE_BASE_PATH}:${env.VITE_SERVER_PORT}/`,
          changeOrigin: true,
          rewrite: (requestPath) =>
            requestPath.replace(new RegExp(`^${env.VITE_BASE_API}`), '')
        }
      }
    },
    build: {
      minify: 'terser',
      manifest: false,
      sourcemap: false,
      outDir,
      terserOptions: {
        compress: {
          drop_console: true,
          drop_debugger: true
        }
      },
      rollupOptions: {
        output: {
          entryFileNames: 'assets/087AC4D233B64EB0[name].[hash].js',
          chunkFileNames: 'assets/087AC4D233B64EB0[name].[hash].js',
          assetFileNames: 'assets/087AC4D233B64EB0[name].[hash].[ext]',
          manualChunks(id) {
            // rollup 的 CJS 互操作辅助模块固定放入 vendor-ui，
            // 避免落到 fallback vendor 造成 vendor-ui <-> vendor 循环 chunk 依赖
            if (id.includes('commonjsHelpers')) return 'vendor-ui'
            if (!id.includes('node_modules')) return
            const pkg = getPackageName(id)
            if (!pkg) return
            // 注意：规则按顺序匹配，先匹配到大件再落到通用分组
            if (
              pkg === 'vue3-sfc-loader' ||
              pkg === 'vue-template-compiler' ||
              pkg === '@vue/component-compiler-utils' ||
              pkg.startsWith('@babel/') ||
              pkg.startsWith('@vue/babel-')
            ) {
              // sfc-loader 运行时拖了整套 Babel 编译链，单独成块，仅代码预览页按需加载
              return 'vendor-sfc-loader'
            }
            if (pkg === 'element-plus' || pkg.startsWith('@element-plus/')) {
              return 'vendor-element-plus'
            }
            if (
              pkg === 'vue' ||
              pkg.startsWith('@vue/') ||
              pkg === 'pinia' ||
              pkg === 'vue-router' ||
              pkg === 'vue-i18n' ||
              pkg.startsWith('@intlify/') ||
              pkg.startsWith('@vueuse/') ||
              // @vueuse/integrations 的运行时依赖，归入 vendor-ui 避免 vendor 循环依赖
              pkg === 'universal-cookie' ||
              pkg === 'vue-demi'
            ) {
              return 'vendor-ui'
            }
            if (pkg === 'echarts' || pkg === 'zrender' || pkg === 'vue-echarts') {
              return 'vendor-charts'
            }
            if (
              pkg.startsWith('@wangeditor/') ||
              pkg.startsWith('@uppy/') ||
              ['slate', 'snabbdom', 'dom7', 'is-hotkey'].includes(pkg)
            ) {
              return 'vendor-editor'
            }
            if (['ace-builds', 'vue3-ace-editor', 'codemirror'].includes(pkg)) {
              return 'vendor-code-editor'
            }
            if (
              pkg.startsWith('@form-create/') ||
              pkg === 'vform3-builds' ||
              pkg === 'js-beautify' ||
              pkg === 'signature_pad'
            ) {
              return 'vendor-form'
            }
            if (pkg === 'tsparticles' || pkg.startsWith('@tsparticles/')) {
              return 'vendor-particles'
            }
            if (['marked', 'marked-highlight', 'highlight.js'].includes(pkg)) {
              return 'vendor-markdown'
            }
            return 'vendor'
          }
        }
      }
    },
    plugins: [
      env.VITE_POSITION === 'open' &&
        vueDevTools({ launchEditor: env.VITE_EDITOR }),
      legacyPlugin({
        targets: [
          'Android > 39',
          'Chrome >= 60',
          'Safari >= 10.1',
          'iOS >= 10.3',
          'Firefox >= 54',
          'Edge >= 15'
        ]
      }),
      vuePlugin(),
      svgBuilder(['./src/plugin/', './src/assets/icons/'], base, outDir, 'assets', mode),
      Banner(
        `\n Product : gva-framework-admin \n Includes Apache-2.0 gin-vue-admin derived code \n Time : ${timestamp}`
      ),
      VueFilePathPlugin('./src/pathInfo.json'),
      UnoCSS(),
      vueRootValidator()
    ]
  }
})
