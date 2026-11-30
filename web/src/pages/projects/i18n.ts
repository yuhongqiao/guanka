import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '项目',
    create: '新建项目',
    code: '编码',
    name: '名称',
    empty: '你还没有参与任何项目',
    emptyAdmin: '新建一个项目，然后把人加进来。',
    emptyUser: '请项目经理把你加进项目。加进去之后，项目会出现在这里。',
    role: '我的角色',
    owner: '负责人',
    phase: '当前阶段',
    overviewEmpty: '还没有可以总览的项目。',
    overviewNote: '健康度、阻塞和缺陷汇总会在报表做好后出现在这里。',
  },
  en: {
    title: 'Projects',
    create: 'New project',
    code: 'Code',
    name: 'Name',
    empty: 'You are not on a project yet',
    emptyAdmin: 'Create a project, then add people to it.',
    emptyUser: 'Ask a project manager to add you. The project shows up here after that.',
    role: 'My role',
    owner: 'Owner',
    phase: 'Current phase',
    overviewEmpty: 'There are no projects to overview yet.',
    overviewNote: 'Health, blockers and bug totals show up here once reports exist.',
  },
}

export default messages
