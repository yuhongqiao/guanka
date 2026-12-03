import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '需求池',
    empty: '需求池是空的，新想法先登记到这里',
    emptyQuiet: '需求池是空的。',
    plan: '排进版本',
    pickVersion: '请选择版本',
    planned: '已排进版本',
    rankUp: '上移',
    rankDown: '下移',
    sort: '排序',
    phase: '需求阶段',
    registered: '登记时间',
  },
  en: {
    title: 'Backlog',
    empty: 'The backlog is empty. Register a new idea here first.',
    emptyQuiet: 'The backlog is empty.',
    plan: 'Plan into a version',
    pickVersion: 'Choose a version',
    planned: 'Planned into the version',
    rankUp: 'Move up',
    rankDown: 'Move down',
    sort: 'Order',
    phase: 'Requirement phase',
    registered: 'Registered',
  },
}

export default messages
