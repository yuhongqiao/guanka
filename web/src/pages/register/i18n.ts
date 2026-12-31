import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '注册账号',
    lead: '注册后自动登录。需要加入已有项目时，请联系项目经理。',
    requiredEmail: '本组织限制注册域名，请填写符合要求的邮箱。',

    aside: '这是普通账号。管理员仍由第一次启动时创建。',
    name: '姓名',
    email: '邮箱',
    password: '密码',
    passwordHint: '至少 8 个字符',
    confirm: '再输入一次密码',
    mismatch: '两次输入的密码不一致',
    closed: '注册已关闭。请联系管理员开通账号。',
    submit: '注册并登录',
    hasAccount: '已有账号？',
    signIn: '登录',
  },
  en: {
    title: 'Create an account',
    lead: 'Sign in automatically after registration. Ask a project manager for access to an existing project.',
    requiredEmail: 'Your organization requires an email from an allowed domain.',

    aside: 'This is an ordinary account. The administrator is created on first start.',
    name: 'Name',
    email: 'Email',
    password: 'Password',
    passwordHint: 'At least 8 characters',
    confirm: 'Password again',
    mismatch: 'The two passwords do not match',
    closed: 'Sign-up is closed. Ask an administrator for an account.',
    submit: 'Register and sign in',
    hasAccount: 'Already have an account?',
    signIn: 'Sign in',
  },
}

export default messages
