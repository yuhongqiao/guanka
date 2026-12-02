import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '阻塞与决策',
    summary: '摘要',
    waiting: '等谁',
    requirements: '相关需求，一行一个编号',
    report: '登记阻塞',
    clear: '解除',
    cleared: '已解除',
    decisions: '决策',
    reason: '理由',
    impact: '影响',
    add: '追加决策',
    reported: '已登记阻塞',
    added: '已追加决策',
    empty: '还没有阻塞。卡住的时候登记一条，写清在等谁。',
    arrived: '依赖已到，可以解除',
    emptyDecisions: '还没有决策。定下来的事记在这里。',
  },
  en: {
    title: 'Blockers and decisions',
    summary: 'Summary',
    waiting: 'Waiting on',
    requirements: 'Requirement codes, one per line',
    report: 'Report a blocker',
    clear: 'Clear',
    cleared: 'Cleared',
    decisions: 'Decisions',
    reason: 'Reason',
    impact: 'Impact',
    add: 'Add a decision',
    reported: 'Blocker reported',
    added: 'Decision added',
    empty: 'No blockers. When work is stuck, report one and say who it is waiting on.',
    arrived: 'The dependency has arrived. You can clear this.',
    emptyDecisions: 'No decisions yet. Write down what was decided.',
  },
}

export default messages
