import { createI18n } from 'vue-i18n'
import zhCN from './lang/zh-CN'
import en from './lang/en'

const messages = {
  'zh-CN': zhCN,
  'en': en
} satisfies Record<'zh-CN' | 'en', typeof zhCN>

const savedLocale = localStorage.getItem('lang') || 'zh-CN'

const i18n = createI18n({
  legacy: false,
  locale: savedLocale,
  fallbackLocale: 'zh-CN',
  messages,
  missingWarn: false,
  fallbackWarn: false
})

export default i18n