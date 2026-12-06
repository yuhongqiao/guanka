import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '需求',
    search: '搜索编号或名称',
    version: '版本',
    phase: '当前阶段',
    all: '全部',
    allVersion: '全部版本',
    allPhase: '全部阶段',
    allPriority: '全部优先级',
    allOwner: '全部负责人',
    pool: '需求池',
    export: '导出 CSV',
    move: '移到版本',
    tasks: '任务数',
    updated: '更新时间',
    empty: '还没有需求。登记一条，它就会出现在这里。',
    emptyQuiet: '还没有需求。',
  },
  en: {
    title: 'Requirements',
    search: 'Search code or name',
    version: 'Version',
    phase: 'Current phase',
    all: 'All',
    allVersion: 'All versions',
    allPhase: 'All phases',
    allPriority: 'All priorities',
    allOwner: 'All owners',
    pool: 'Backlog',
    export: 'Export CSV',
    move: 'Move to a version',
    tasks: 'Tasks',
    updated: 'Updated',
    empty: 'No requirements yet. Register one and it shows up here.',
    emptyQuiet: 'No requirements yet.',
  },
}

export default messages
