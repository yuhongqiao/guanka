import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    nav: '评审',
    title: '评审',
    pending: '待我验收 {count}',
    mine: '只看待我验收',
    all: '全部',
    empty: '需求做完一关后在这里申请验收，验收人都通过就过关。',
    emptyQuiet: '还没有评审。',
  },
  en: {
    nav: 'Reviews',
    title: 'Reviews',
    pending: 'Waiting for me {count}',
    mine: 'Waiting for me',
    all: 'All',
    empty:
      'When a requirement finishes a gate, request acceptance here. It passes when every reviewer accepts.',
    emptyQuiet: 'No reviews yet.',
  },
}

export default messages
