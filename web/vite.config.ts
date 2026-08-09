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
            if (!id.includes('node_modules')) return
            if (
              id.includes('vue') ||
              id.includes('pinia') ||
              id.includes('vue-router') ||
              id.includes('vue-i18n') ||
              id.includes('element-plus') ||
              id.includes('@element-plus')
            ) {
              return 'vendor-ui'
            }
            if (id.includes('echarts') || id.includes('zrender')) {
              return 'vendor-charts'
            }
            if (id.includes('@wangeditor')) return 'vendor-editor'
            if (id.includes('ace-builds') || id.includes('vue3-ace-editor')) {
              return 'vendor-code-editor'
            }
            if (id.includes('@vue-office')) return 'vendor-office'
            if (id.includes('tsparticles') || id.includes('@tsparticles')) {
              return 'vendor-particles'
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
