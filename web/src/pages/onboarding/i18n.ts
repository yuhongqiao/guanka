import type { LocaleMessages } from '@/i18n'

const messages: LocaleMessages = {
  'zh-CN': {
    title: '接入已有项目',
    repo: '仓库同步',
    repoNone: '还没有绑定仓库',
    repoBound: '已绑定，还没有同步',
    repoOk: '最近一次同步成功',
    repoFail: '最近一次同步没有成功',
    imported: '已导入的需求',
    backfilled: '已补录的阶段',
    dependencies: '外部依赖',
    instructionsTitle: '交给 AI 的说明',
    copy: '复制',
    copied: '已复制',
    noneYet: '还没有导入需求。把下面的说明交给 AI，登记进需求池后再回来补录。',
    pool: '还在需求池里，排进版本之后才能补录。',
    backfill: '补录已通过的阶段',
    backfillTitle: '补录',
    passedOn: '实际通过日期',
    evidence: '依据',
    needBoth: '每个阶段都要填实际通过日期和依据。',
    confirmBackfill: '确认补录',
    recorded: '已补录',
    confirmBackfillBody: '这些阶段会记成已通过，通过日期用你填的那天，不是今天。每条会写一条决策。',
    download: '下载仓库模板',
    finish: '结束接入',
    confirmFinish: '结束接入',
    finished: '已结束接入',
    confirmFinishBody: '结束后不能再补录。已经补录的阶段保持通过。',
    instructions: `把下面这段交给 AI。令牌放在环境变量 GUANKA_TOKEN 里，不要写进仓库。

系统地址：{url}
看板：{board}
MCP：{mcp}

请用本项目的令牌读仓库，然后：
1. 用 create_requirement 把已有需求登记进需求池：pool 为 true，source 为 import，先不要指定版本。
2. 用 create_dependency 登记外部依赖（对方、类型、需要对方提供什么、关联的需求编号）。
3. 任务用导入或 create_task。前面的阶段在系统里通过之后，才能给后面的阶段建任务。
4. 停下来，让项目经理确认需求、排进版本，并把已经过了的阶段补录上。不要自己把阶段标成通过。`,
  },
  en: {
    title: 'Bring in an existing project',
    repo: 'Repository sync',
    repoNone: 'No repository is bound',
    repoBound: 'Bound, not synced yet',
    repoOk: 'The last sync succeeded',
    repoFail: 'The last sync did not succeed',
    imported: 'Imported requirements',
    backfilled: 'Recorded phases',
    dependencies: 'External dependencies',
    instructionsTitle: 'Instructions for the AI',
    copy: 'Copy',
    copied: 'Copied',
    noneYet:
      'Nothing is imported yet. Give the instructions below to the AI, then come back to record the phases.',
    pool: 'Still in the backlog. Schedule it into a version before recording a phase.',
    backfill: 'Record phases that already passed',
    backfillTitle: 'Record a pass',
    passedOn: 'Actual pass date',
    evidence: 'Evidence',
    needBoth: 'Each phase needs the actual pass date and the evidence.',
    confirmBackfill: 'Record phases',
    recorded: 'Phases recorded',
    confirmBackfillBody:
      'These phases are marked passed on the dates you enter, not today. Each one writes a decision.',
    download: 'Download the repository template',
    finish: 'End onboarding',
    confirmFinish: 'End onboarding',
    finished: 'Onboarding ended',
    confirmFinishBody:
      'After this you cannot record past phases. Phases already recorded stay passed.',
    instructions: `Give this to the AI. Put the token in the GUANKA_TOKEN environment variable. Do not commit the token.

System: {url}
Board: {board}
MCP: {mcp}

Use this project's token, read the repository, then:
1. Register existing requirements with create_requirement. Set pool to true and source to import. Do not set a version yet.
2. Register external dependencies with create_dependency: the other party, the kind, what they must provide, and the requirement codes.
3. Import tasks, or use create_task. A later phase can get a task only after the earlier phases have passed in the system.
4. Stop. The project manager confirms the requirements, schedules them into a version, and records phases that already passed. Do not mark a phase passed yourself.`,
  },
}

export default messages
