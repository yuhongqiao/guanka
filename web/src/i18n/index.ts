import { createI18n } from 'vue-i18n'
import { common } from './common'

export const LOCALES = ['zh-CN', 'en'] as const
export type Locale = (typeof LOCALES)[number]
export type MessageTree = { [key: string]: string | MessageTree }
export type LocaleMessages = Record<Locale, MessageTree>

// Each page folder exports its messages from i18n.ts; they live under the folder's name,
// e.g. pages/home/i18n.ts → t('home.title'). Adding a page never edits this file.
const pageMessages = import.meta.glob<{ default: LocaleMessages }>('../pages/*/i18n.ts', {
  eager: true,
})

function collectMessages(): LocaleMessages {
  const messages: LocaleMessages = { 'zh-CN': { ...common['zh-CN'] }, en: { ...common.en } }
  for (const [path, module] of Object.entries(pageMessages)) {
    const page = path.split('/').at(-2)
    if (!page) continue
    for (const locale of LOCALES) {
      messages[locale][page] = module.default[locale]
    }
  }
  return messages
}

export const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  fallbackLocale: 'en',
  messages: collectMessages(),
})
