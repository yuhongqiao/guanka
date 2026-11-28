import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    nav: '设置',
    title: '项目设置',
    general: '基本信息',
    members: '成员',
    phases: '阶段',
    agents: 'AI 代理',
    email: '邮箱',
    tokenOnce: '令牌只显示这一次',
    mcp: '接入配置',
    criteria: '过闸标准，一行一条',
    passRule: '通过规则',
    approvers: '验收人',
    kind: '类型',
    role: '角色',
    copy: '复制',
    copied: '已复制',
    lastUsed: '最后使用 {time}',
    revokePermanent: '吊销后不能恢复，要换令牌就新建代理',
    confirmRevoke: '确定吊销这个代理？吊销后不能恢复。',
    confirmCloseToken: '关掉后就再也看不到这个令牌，确定关闭？',
    pick: '从已有的人里选',
    missingAccount: '这个邮箱还没有账号。先在组织里添加这个人。',
    waiting: '等待第一次连接',
    connected: '已连接',
    guideClaude: 'Claude Code',
    guideCursor: 'Cursor',
    guideCodex: 'Codex',
    guideOther: '其他',
    stepsClaude:
      '把令牌设成环境变量 GUANKA_TOKEN。把下面的内容存成项目根目录的 .mcp.json，不要把令牌写进这个文件。重启 Claude Code，把第一句话发给它。',
    stepsCursor:
      '把下面的内容存成自己电脑上的 ~/.cursor/mcp.json，不要提交到仓库。保存后重启 Cursor，把第一句话发给它。',
    stepsCodex:
      '把令牌设成环境变量 GUANKA_TOKEN。把下面几行加进 ~/.codex/config.toml。重启 Codex，把第一句话发给它。',
    stepsOther: '任何支持 Streamable HTTP 的客户端都可以接。地址和请求头如下。把第一句话发给它。',
    firstWords:
      '这个项目由 Guanka 管理。开工前调用 get_board，再按编号调用 get_requirement。状态、认领和验收申请只通过这些工具，不要写进文件。阶段先 start_phase，再建任务并 claim_task。做完用 complete_task，完成依据写测试命令和结果。申请验收用 request_review。系统拒绝的操作不要绕过，告诉我原因。',
    copyConfig: '复制配置',
    copyWords: '复制第一句话',
  },
  en: {
    nav: 'Settings',
    title: 'Project settings',
    general: 'General',
    members: 'Members',
    phases: 'Phases',
    agents: 'AI agents',
    email: 'Email',
    tokenOnce: 'The token is shown only once',
    mcp: 'Connection snippet',
    criteria: 'Gate criteria, one per line',
    passRule: 'Pass rule',
    approvers: 'Approvers',
    kind: 'Kind',
    role: 'Role',
    copy: 'Copy',
    copied: 'Copied',
    lastUsed: 'Last used {time}',
    revokePermanent: 'A revoked agent cannot be restored. Create a new agent to replace the token.',
    confirmRevoke: 'Revoke this agent? This cannot be undone.',
    confirmCloseToken: 'This token will not be shown again. Close it?',
    pick: 'Choose an existing person',
    missingAccount: 'This email has no account. Add the person in the organization first.',
    waiting: 'Waiting for the first connection',
    connected: 'Connected',
    guideClaude: 'Claude Code',
    guideCursor: 'Cursor',
    guideCodex: 'Codex',
    guideOther: 'Other',
    stepsClaude:
      'Set the token as the GUANKA_TOKEN environment variable. Save the text below as .mcp.json in the project root, and do not put the token in that file. Restart Claude Code and send it the first sentence.',
    stepsCursor:
      'Save the text below as ~/.cursor/mcp.json on your own computer. Do not commit it. Restart Cursor and send it the first sentence.',
    stepsCodex:
      'Set the token as the GUANKA_TOKEN environment variable. Add the lines below to ~/.codex/config.toml. Restart Codex and send it the first sentence.',
    stepsOther:
      'Any client that speaks Streamable HTTP can connect. The address and header are below. Send it the first sentence.',
    firstWords:
      'This project is managed by Guanka. Call get_board before you start, then get_requirement by code. Change status, claim work, and request acceptance only through these tools. Do not write status into files. Call start_phase, then create a task and claim_task. When the work is done, call complete_task with the test command and result. Call request_review to ask for acceptance. If the system refuses, tell me why and do not bypass it.',
    copyConfig: 'Copy configuration',
    copyWords: 'Copy the first sentence',
  },
}

export default messages
