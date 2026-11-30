import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '注册账号',
    lead: '注册后就可以进项目。',
    aside: '这是普通账号。管理员仍由第一次启动时创建。',
    name: '姓名',
    email: '邮箱',
    password: '密码',
    passwordHint: '至少 12 个字符',
    confirm: '再输入一次密码',
    mismatch: '两次输入的密码不一致',
    closed: '注册已关闭。请联系管理员开通账号。',
    submit: '注册并进入',
    hasAccount: '已有账号？',
    signIn: '登录',
  },
  en: {
    title: 'Create an account',
    lead: 'Register, then open a project.',
    aside: 'This is an ordinary account. The administrator is created on first start.',
    name: 'Name',
    email: 'Email',
    password: 'Password',
    passwordHint: 'At least 12 characters',
    confirm: 'Password again',
    mismatch: 'The two passwords do not match',
    closed: 'Sign-up is closed. Ask an administrator for an account.',
    submit: 'Register and continue',
    hasAccount: 'Already have an account?',
    signIn: 'Sign in',
  },
}

export default messages
