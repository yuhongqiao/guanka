import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '个人资料',
    must: '首次登录或密码被重置，请先修改密码',
    name: '姓名',
    email: '邮箱',
    department: '部门',
    job: '职位',
    phone: '电话',
    mail: '接收邮件通知',
    save: '保存',
    saved: '已保存',
    old: '当前密码',
    next: '新密码',
    confirm: '确认新密码',
    change: '修改密码',
    mismatch: '两次输入的新密码不一致',
    changed: '密码已修改',
  },
  en: {
    title: 'Profile',
    must: 'The password was set for you. Change it before continuing',
    name: 'Name',
    email: 'Email',
    department: 'Department',
    job: 'Job title',
    phone: 'Phone',
    mail: 'Email notifications',
    save: 'Save',
    saved: 'Saved',
    old: 'Current password',
    next: 'New password',
    confirm: 'Confirm the new password',
    change: 'Change password',
    mismatch: 'The two new passwords do not match',
    changed: 'Password changed',
  },
}

export default messages
