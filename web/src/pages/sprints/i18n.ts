import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '迭代',
    empty: '还没有迭代。不建迭代也可以按阶段闸门走。',
    create: '新建迭代',
    name: '名称',
    goal: '目标',
    start: '开始',
    end: '结束',
    version: '版本',
    progress: '{done} / {total}',
    hours: '预计 {hours} 小时',
    planning: '规划中',
    active: '进行中',
    closed: '已结束',
  },
  en: {
    title: 'Sprints',
    empty: 'No sprints yet. A project can still follow the gates without one.',
    create: 'New sprint',
    name: 'Name',
    goal: 'Goal',
    start: 'Start',
    end: 'End',
    version: 'Version',
    progress: '{done} / {total}',
    hours: '{hours} hours estimated',
    planning: 'Planned',
    active: 'In progress',
    closed: 'Closed',
  },
}

export default messages
