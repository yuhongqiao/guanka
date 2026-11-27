import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '六个阶段',
    subtitle: '每个阶段由人验收通过后，才进入下一阶段。',
    loading: '加载中…',
    failed: '加载失败：{message}',
  },
  en: {
    title: 'Six phases',
    subtitle: 'Each phase must be accepted by a person before the next one starts.',
    loading: 'Loading…',
    failed: 'Failed to load: {message}',
  },
}

export default messages
