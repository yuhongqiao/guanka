import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '系统信息',
    version: '版本号',
    migration: '数据库迁移版本',
    queued: '排队',
    running: '正在跑',
    failed: '失败',
    disk: '附件占用',
    bytes: '{n} 字节',
    publicUrl: '公开地址',
    prototypeUrl: '原型地址',
    recent: '最近的失败',
    noFailures: '没有失败的任务',
  },
  en: {
    title: 'System info',
    version: 'Version',
    migration: 'Database migration',
    queued: 'Queued',
    running: 'Running',
    failed: 'Failed',
    disk: 'Attachment disk use',
    bytes: '{n} bytes',
    publicUrl: 'Public URL',
    prototypeUrl: 'Prototype URL',
    recent: 'Recent failures',
    noFailures: 'No failed jobs',
  },
}

export default messages
