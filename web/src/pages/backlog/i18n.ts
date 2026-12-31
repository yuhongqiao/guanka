import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '待排期',
    hint: '这里列出尚未安排版本的需求。',
    empty: '暂无待排期需求，可以先登记新想法',
    emptyQuiet: '暂无待排期需求。',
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
    title: 'Unscheduled',
    hint: 'Requirements without a version appear here.',
    empty: 'No unscheduled requirements. Register a new idea here.',
    emptyQuiet: 'No unscheduled requirements.',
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
