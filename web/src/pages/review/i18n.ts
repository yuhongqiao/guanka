import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '阶段验收',
    applicant: '申请人',
    selfCheck: '自查说明',
    criteria: '过闸标准',
    approvers: '验收人',
    comment: '意见',
    issues: '遗留问题',
    deadline: '期限',
    coverage: '覆盖需求',
    status: '评审结论',
    verdict: '结论',
    confirmVote: '提交后不能修改，确定提交这张票？',
    confirmWithdraw: '确定撤回这次验收？',
  },
  en: {
    title: 'Phase review',
    applicant: 'Applicant',
    selfCheck: 'Self check',
    criteria: 'Gate criteria',
    approvers: 'Approvers',
    comment: 'Comment',
    issues: 'Leftover issues',
    deadline: 'Deadline',
    coverage: 'Requirements',
    status: 'Outcome',
    verdict: 'Conclusion',
    confirmVote: 'You cannot change this vote later. Submit it?',
    confirmWithdraw: 'Withdraw this review?',
  },
}

export default messages
