import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    nav: '评审',
    title: '评审',
    pending: '待我验收 {count}',
    mine: '只看待我验收',
    all: '全部',
    queue: '待审',
    search: '搜索版本、阶段或申请人',
    allVersion: '全部版本',
    allPhase: '全部阶段',
    allStatus: '全部状态',
    requirement: '需求编号',
    noMatch: '没有符合条件的评审。',
    sort_created: '按时间',
    sort_version: '按版本',
    sort_phase: '按阶段',
    sort_applicant: '按申请人',
    sort_status: '按状态',
    empty: '需求做完一关后在这里申请验收，验收人都通过就过关。',
    emptyQuiet: '还没有评审。',
  },
  en: {
    nav: 'Reviews',
    title: 'Reviews',
    pending: 'Waiting for me {count}',
    mine: 'Waiting for me',
    all: 'All',
    queue: 'Pending',
    search: 'Search version, phase, or applicant',
    allVersion: 'All versions',
    allPhase: 'All phases',
    allStatus: 'All statuses',
    requirement: 'Requirement',
    noMatch: 'No reviews match.',
    sort_created: 'By time',
    sort_version: 'By version',
    sort_phase: 'By phase',
    sort_applicant: 'By applicant',
    sort_status: 'By status',
    empty:
      'When a requirement finishes a gate, request acceptance here. It passes when every reviewer accepts.',
    emptyQuiet: 'No reviews yet.',
  },
}

export default messages
